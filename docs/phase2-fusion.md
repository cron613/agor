# Phase 2 (1차) — LOCAL/CONST·LOCAL/LOCAL 슈퍼인스트럭션 융합

Phase 0에서 잡은 `fib(27)` 벤치마크를 실측 프로파일링(`go test ./internal/vm/
-cpuprofile=...`)한 결과, 예상했던 "박싱/타입 디스패치"가 아니라 **VM.loop
자체의 디스패치 오버헤드(52.94% flat)와 함수 호출 오버헤드(doCall,
23.53% cum)** 가 압도적으로 컸다. `intArith`/`runtime.convT64`(박싱)는 합쳐도
4% 수준 — 가설이 아니라 실측으로 이걸 먼저 확인한 뒤 방향을 잡았다.

## 적용한 최적화

`LOAD_LOCAL; CONST; <op>` 와 `LOAD_LOCAL; LOAD_LOCAL; <op>` (op ∈ {ADD, SUB,
MUL, LT, GT, LE, GE}) 패턴을 각각 `*_LC`/`*_LL` 슈퍼인스트럭션 하나로 융합한다
(`internal/compiler/optimize.go`의 `fuseLocalOps`, `internal/bytecode/opcode.go`
의 `OpAddLC` 등). `n - 1`, `i < n`처럼 반복문·재귀의 거의 모든 루프 카운터/
비교식이 이 패턴이다.

- 두 피연산자 인덱스는 기존 `Instruction.A`(int32)에 16비트씩 비트 패킹
  (`bytecode.PackAB`/`UnpackAB`) — Instruction 구조체도 `.agorc` 포맷도 전혀
  바뀌지 않는다 (버전업 불필요).
- 안전성은 기존 상수 접기 패스(`foldConstants`)가 이미 의존하던 것과 같은
  불변식에 기댄다: 컴파일러는 점프 타깃을 표현식 중간에 두지 않는다. 그래서
  3-명령 윈도우를 같은 자리에서 교체(두 번째·세 번째는 `OpNop`)해도 다른
  곳의 점프 주소는 전혀 바뀌지 않는다.
- 실행 시 `execFused`(`internal/vm/ops.go`)가 **기존** `intArith`/
  `binaryArith`/`intCompare`/`compare`를 그대로 재사용 — 오버플로/0-나눗셈/
  NaN/타입 불일치 처리를 한 글자도 새로 안 짰다. 피연산자를 스택이 아니라
  로컬/상수에서 직접 읽어올 뿐, 계산 로직은 동일 함수 호출.

## 측정 결과

같은 세션에서 `git stash`로 전/후를 번갈아 측정 (`-benchtime=40x -count=10`,
노트북 백그라운드 부하로 흔들리는 환경이라 **최솟값**을 기준으로 비교):

| | 최솟값 (10회 중) |
|---|---|
| 적용 전 | 84.3 ms |
| 적용 후 | 54.9 ms |

약 **35% 단축**. CPU 프로파일 비교에서도 `push`/`pop`/`memmove`/
`typedslicecopy`/`growLocals`의 비중이 전부 줄어든 것을 확인 — 융합이 노린
대로 스택 push/pop 왕복을 줄인 효과이지, 측정 노이즈가 아니다.

**주의**: `OpNop` 패딩 방식이라 VM.loop의 반복 횟수 자체(디스패치 비용의
근본 원인)는 줄지 않았다 — 융합 윈도우당 여전히 3번 루프를 돈다, 그중
2번이 NOP일 뿐. 다음으로 더 큰 폭의 개선을 원하면 NOP를 실제로 제거하고
점프 주소를 재패치하는 코드 압축 패스가 필요하다 (지금은 그 복잡도/위험을
피하려고 안 했다).

## 검증

- `go test ./...` 전체 통과.
- `internal/compiler/optimize_test.go`: 융합이 실제로 일어나는지(`SUB_LC`,
  `ADD_LL` 등장, 원래 opcode는 사라짐), 상수가 아닌 변수는 상수 접기와
  혼동되지 않는지, 점프 타깃이 깨지지 않는지(`fib(12)`가 여전히 맞게 컴파일
  되는지) 검증.
- `internal/vm/vm_test.go`의
  `TestFusedSuperinstructionsMatchUnfusedSemantics`: 재귀(fib), local-local
  덧셈/비교, int/float 혼합 연산, 그리고 **융합된 경로를 통한 정수 오버플로
  에러**까지 — 언패치드(unfused) 경로와 동일한 결과·동일한 에러를 내는지
  런타임으로 직접 확인.
