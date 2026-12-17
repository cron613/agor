# Phase 0 결과 & Phase 1 (IR·CFG·의존성 분석)

이 문서는 Agor를 범용/고성능 수치 연산·AI 학습 언어로 확장하는 로드맵의 Phase 0
분석 결과와, 그 위에서 수행한 Phase 1(IR, 제어 흐름, 의존성 분석) 구현을
기록한다. 전체 로드맵(사전 할당 연산 버퍼, 사용자 정의 연산자, 텐서/자동미분,
Assembly/Haskell 보조 엔진, 고정소수점·대규모 수 지원 등)은 여러 단계에 걸쳐
독립적으로 빌드·검증 가능해야 한다는 원칙에 따라, 이번 변경은 **Phase 1 범위로
한정**했다 — 이후 단계는 아래 "다음 단계" 참고.

## Phase 0 — 기존 코드 분석 결과

- 빌드/테스트: `go build ./...`, `go test ./...` 모두 통과 (lexer, parser,
  checker, compiler, vm, cmd/agor).
- 성능 기준선: `BenchmarkFib-8` (`internal/vm/bench_test.go`, `fib(27)`) —
  약 90–125 ms/op (이 노트북에서 반복 측정한 범위, 백그라운드 부하로 변동),
  **13089 B/op, 1010 allocs/op는 반복 측정에서 안정적**. 이후 단계 성능 비교의
  기준값은 시간이 아니라 allocs/op·B/op로 삼는 것이 이 환경에서는 더 신뢰할 수
  있다.
- 아키텍처: lexer → parser → ast → **compiler(AST→바이트코드 직접 컴파일, IR
  없음)** → `bytecode.Chunk` → vm. 런타임 값은 `any`로 박싱 (의도적 선택,
  `internal/vm/value.go` 참고 — 태그드 유니온을 실측 비교해 폐기한 결정이므로
  새 숫자 표현은 이 벤치마크를 이겨야 함). 기존 최적화는 상수 접기 1패스뿐
  (`internal/compiler/optimize.go`). 함수 호출은 이미 locals arena로
  최적화되어 있음 (`internal/vm/vm.go`). IR/CFG/의존성 분석, 타입 특화,
  벡터/텐서, 사용자 정의 연산자, 고정소수점/빅넘버, Assembly, Haskell 연동은
  전무.

## Phase 1 — `internal/ir`

새 패키지 `internal/ir`가 `internal/compiler`와 **나란히** 존재한다. 기존
ast→bytecode 컴파일러는 전혀 수정하지 않았고, `internal/vm` 실행 경로도
건드리지 않았다 — `ir.Build`는 분석 전용이며 아직 아무것도 실행하지 않는다.

- `types.go` — `Value`(SSA 식별자), `Type`, `NumKind`(Phase 2+ 고정소수점/
  빅넘버를 위한 자리표시자, 현재는 항상 `NumDefault`).
- `instr.go` — 로드맵이 요구하는 필드를 모두 가진 `Instruction`
  (연산 종류/피연산자/결과/자료형/자료형 확정 여부/순수성/부작용/예외
  가능성/비용/벡터화·일괄처리·미분 가능성/소스 위치).
- `block.go` — `BasicBlock`, 네 가지 종단 명령(`Jump`/`Branch`/`ForBranch`/
  `Ret`), `Function`, `Module`.
- `build.go` — AST→IR 빌더. 지역 변수는 실제 SSA 값으로 추적하고(map 기반
  "현재 정의" 전파 + 병합 지점에서 Phi 삽입), 전역 변수는 `OpLoadGlobal`/
  `OpStoreGlobal`로 명시적으로 남긴다 — 전역은 `spawn`된 다른 태스크가 바꿀 수
  있는 공유 가변 상태이므로, 지역처럼 "값을 그대로 재사용"하면 틀릴 수 있기
  때문이다 (`internal/vm`의 `globalsMu` 참고). if/while/for/`and`/`or`
  단축평가 모두 실제 CFG 분기로 lowering했고, while/for 루프는 preheader/
  header/body/latch/exit 구조로 구성해 루프-캐리 변수에 올바른 2-피연산자
  Phi(선행 블록, latch)를 둔다.
- `depgraph.go` — 독립 연산 탐지. 로드맵 예시 그대로 테스트됨: `a=x+y`,
  `b=p+q`가 서로 독립, `c=a*b`는 둘 다에 의존. `IndependentGroups`는 같은
  Op의 명령어들을 상호 독립적인 묶음으로 나눠, 향후 배치 실행기(Phase 4)의
  입력이 될 수 있는 후보를 식별만 한다 — 아직 실행을 바꾸지 않는다.
- `print.go` — `%1 = ADD x, y` 형식의 텍스트 덤프.
- `agor irdump <file.agor>` — `agor check`와 같은 모양의 읽기 전용 CLI.

### 의도적 한계 (Phase 1 범위)

- 전역 변수는 SSA로 추적하지 않는다 — 한 전역을 두 번 읽으면 매번 별도의
  `OpLoadGlobal`이 생긴다 (`TestGlobalLoadsAreNotAliased` 참고). 이는 보수적
  선택이지 버그가 아니다: 동시성(`spawn`)이 전역을 바꿀 수 있어서, 메모리
  별칭 분석 없이 "같은 값"이라고 가정하면 틀릴 수 있다.
- List/Dict 인덱싱·속성 접근은 `MayPanic`/부작용만 표시하고 별칭 분석은 하지
  않는다 — 같은 이유.
- `Type`/`TypeOK`는 리터럴 외에는 보수적으로 Unknown/false로 둔다. Agor는
  동적 타입이므로 Phase 1은 정보 제공용이고 실행에 영향을 주지 않는다.
- 완전한 minimal/pruned SSA가 아니라 실용적 semi-SSA다 (로드맵이 허용하는
  "SSA 또는 SSA에 준하는" 범위).

### 검증

- `go test ./...` 전체 통과 (기존 패키지 동작 변화 없음).
- `go test ./internal/ir/...` — 직선형 산술(로드맵 예시), if/else 병합,
  while/for 루프 Phi, 재귀 호출(`fib`), break/continue, 덤프 형식을 검증하는
  9개 테스트.
- `go test ./internal/vm/ -bench=. -benchmem` — allocs/op·B/op가 Phase 0
  기준값과 동일 (1010 allocs/op, ~13089 B/op) — IR 추가가 실행 경로에 전혀
  영향을 주지 않았음을 확인.

## 다음 단계 (이번 범위 아님)

- Phase 2: 타입 특화/전용 Opcode, IR 기반 최적화 — 부동소수점/고정소수점
  선택과 대규모 수 지원이 여기서 `NumKind`로 처음 등장.
- Phase 3~10: 사용자 정의 연산자, 사전 할당 버퍼/비트마스크, 실행 계획기,
  텐서/자동미분, Assembly, Haskell — Phase 1/2 검증 전에는 착수하지 않는다.
