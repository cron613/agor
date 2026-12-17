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
- 3-명령 윈도우를 같은 자리에서 교체(두 번째·세 번째는 `OpNop`)하므로 다른
  곳의 점프 주소는 전혀 바뀌지 않는다. 처음엔 "컴파일러는 점프 타깃을 표현식
  중간에 두지 않는다"는 불변식에 기대었는데, **그 불변식은 거짓이었다**: `x
  and y` / `x or y`는 오른쪽 피연산자만 건너뛰는 조건부 점프를 내보내고, 그
  단락 평가가 더 큰 식의 피연산자로 쓰이면(`(x or a) + b`) 점프가 융합
  윈도우의 세 번째 명령(`LOAD_LOCAL b`)에 떨어진다. 그대로 융합하면
  `compactNops`가 그 점프를 융합 명령 **다음**으로 재배치해 덧셈을 통째로
  건너뛰었다(`f(10, 20, 3)`이 13이 아니라 10). 그래서 지금은 패스 시작 시
  청크의 점프 타깃 집합을 한 번 계산해(`jumpTargets`) 내부에 점프가 들어오는
  윈도우는 접기(`foldConstants`)·융합(`fuseLocalOps`) 모두 거부한다
  (`interiorIsJumpTarget`). 첫 명령으로 진입하는 점프는 그대로 허용한다 —
  교체본이 그 명령이 하던 일과 정확히 같기 때문.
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

**주의** (1차 측정 시점의 한계, 아래에서 해소): `OpNop` 패딩 방식이라
VM.loop의 반복 횟수 자체(디스패치 비용의 근본 원인)는 줄지 않았다 — 융합
윈도우당 여전히 3번 루프를 돈다, 그중 2번이 NOP일 뿐.

## 후속: NOP 제거 + 점프 재배치 (`compactNops`)

위 한계를 그대로 해소했다. `optimizeChunk`가 `foldConstants`/`fuseLocalOps`
다음에 `compactNops`(`internal/compiler/optimize.go`)를 한 번 더 돌려서
남은 모든 `OpNop`을 실제로 제거하고, 점프 계열 opcode(`OpJump`,
`OpJumpIfFalse`, `OpJumpIfFalseOrPop`, `OpJumpIfTrueOrPop`, `OpForIter`)의
절대 주소만 새 위치로 재계산한다.

- 안전성: 접기·융합 패스가 "내부에 점프가 들어오는 윈도우"를 거부하므로
  (위 항목 참고), 살아 있는 점프 타깃은 항상 실제 명령이고 새 위치로 그대로
  매핑된다. 그래도 방어적으로, 혹시라도 그런 경우가 있다면
  "NOP로 점프"와 "NOP 바로 다음 실제 명령으로 점프"는 같은 동작이므로,
  모든 NOP 위치를 "그 이후 가장 가까운 살아있는 명령의 새 위치"로 매핑해
  어느 쪽이든 안전하게 처리한다.
- `fib(27)` 실제 컴파일 결과로 확인: 원래 20개 안팎이던 함수 본문이 NOP
  없이 14개 명령으로, `JUMP_IF_FALSE`의 타깃도 정확히 재계산됨(수작업
  디스어셈블로 확인).

재측정 (같은 방식, `git stash`로 "융합만" vs "융합+압축"을 같은 세션에서
번갈아 측정, `-benchtime=40x -count=10`, 워밍업 이후 안정 구간 기준):

| | 안정 구간 |
|---|---|
| 융합만 | ~77–93 ms |
| 융합 + NOP 압축 | ~70–85 ms |

압축 자체로 추가 **10~15%** 단축. 융합이 가장 큰 몫(스택 push/pop 제거)을
이미 가져갔고, 압축은 그 위에 디스패치 횟수를 실제로 줄인 추가분 — 기대한
방향이 맞다는 걸 확인했지만, 융합 자체보다는 작은 폭이었다.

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
- `compactNops` 전용: `TestCompactNopsRemovesAllPadding`(상수 접기+융합이
  같이 섞인 프로그램에서 `OpNop`이 하나도 안 남는지), `TestCompactNopsRepatchesEveryJumpKind`
  (elif/else, `and`/`or`, while의 break·continue, for — 점프 계열 opcode
  전부를 쓰는 프로그램을 컴파일해 모든 타깃이 코드 범위 안을 가리키는지
  구조적으로 확인), `TestCompactNopsRepatchesControlFlowEndToEnd`(같은 종류의
  프로그램을 실제로 실행해 손으로 미리 계산한 결과와 정확히 일치하는지 —
  구조만 맞고 로직은 틀리는 경우까지 잡기 위한 종단 간 테스트).
