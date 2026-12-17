# `for` 루프 안에서 `return`하면 이터레이터가 스택에 새는 버그

## 발견 경위

메타서큘러 인터프리터를 Agor로 짜서 테스트하던 중 `print(f(5))`처럼 아주
평범한 호출이 `'*vm.iterator' object is not callable`로 깨지는 걸 발견했다.
이번 세션의 최적화(융합/압축/doCall) 때문인가 의심해서 세션 시작 커밋
(`837f804`)으로 되돌려 같은 테스트를 돌려봤는데 **거기서도 똑같이
깨졌다** — 이번 세션 변경과 무관한, 원래부터 있던 버그였다.

반복적으로 범위를 좁혀서 다음 7줄로 최소 재현에 도달했다:

```agor
func f(x):
    for i in range(3):
        if i == 1:
            return x
    return -1

print(f(10))
print(f(20))  # 이 근처에서 깨짐
```

## 원인

`for` 루프의 이터레이터는 `OpGetIter`가 스택에 한 번 올려두고, 루프가
끝까지 돌아 정상 종료할 때 컴파일러가 붙여 둔 트레일링 `OpPop`
(`internal/compiler`의 `compileFor`, "discard exhausted iterator" 주석
참고)만 그걸 내린다. `break`는 안전하다 — 어차피 그 같은 트레일링
`OpPop` 위치로 점프하니까. 하지만 **`return`은 `OpReturn`으로 곧장
빠져나가면서 이 트레일링 정리를 완전히 건너뛴다.** 그 결과 `for` 루프
안에서 `return`할 때마다 이터레이터 하나가 스택에 영원히 남는다.

VM이 반환값을 처리하는 방식(`vm.pop()`으로 반환값만 쏙 빼고, 나머지는
안 건드린 채 프레임만 정리)상, 이 "구멍 난" 스택 슬롯은 호출자가
기대하는 "콜 이후 스택이 정확히 반환값 하나만큼만 늘어나 있다"는 가정을
깨버린다. 누적되면 나중의 아무 스택 연산이나 엉뚱한 값(이번 경우 버려진
이터레이터)을 읽게 되고, 그게 CALL 명령의 피호출자로 쓰이면 지금 본
에러가 난다. 단 한 번만 새면 바로 안 터질 수도 있어서, 반복 호출로만
드러난다 — 이게 테스트에서 안 걸렸던 이유.

## 고침

`internal/compiler`: `loopCtx`에 `isFor bool` 추가(`for`만 true,
`while`은 스택에 아무것도 안 남기므로 false). `return`을 컴파일할 때
`c.loopStack`에서 `isFor`인 것의 개수를 세어 `OpReturn`의 피연산자 `A`로
싣는다.

`internal/vm`: `OpReturn`이 반환값을 pop한 직후, `A`번만큼 추가로
pop해서 새는 이터레이터들을 치운다.

`.agorc` 포맷 변경 없음(기존에 `A`는 항상 0이었던 자리를 재활용).

## 검증

- `go test ./...` 전체 통과.
- `internal/vm/vm_test.go`에 4개 회귀 테스트 추가:
  `TestReturnInsideForLoopDoesNotLeakIterator`(단일 루프, 반복 호출),
  `TestReturnInsideNestedForLoopsDiscardsBothIterators`(이중 루프, 둘 다
  새지 않는지), `TestReturnInsideForInsideWhileOnlyDiscardsForIterator`
  (`while` 안의 `for` — `while`은 카운트에 안 들어가는지),
  `TestBreakInsideForLoopStillCleansUpIterator`(`break`는 원래도
  괜찮았다는 걸 재확인하는 회귀 가드).
- 수정 전 코드로 직접 되돌려서(`git stash`) 위 4개 중 `return` 관련
  3개가 **실제로 실패**하고 `break` 테스트는 **수정 전에도 통과**하는
  것까지 확인 — 테스트 자체가 진짜 그 버그를 잡는지 검증했다.
