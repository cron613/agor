// Agor Playground front end. Loads the Go-compiled agor.wasm module and
// calls into it through the single __agor_run(source) bridge that
// wasm/main.go exports — no build step or install needed for whoever
// opens this page, only for whoever (re)compiles it.

declare class Go {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}

declare const __agor_run: ((source: string) => string) | undefined;

const EXAMPLES: Record<string, string> = {
  hello: `# 첫 프로그램: 환영 메시지 출력하기
name = "세상"
print("안녕, " + name + "!")
`,
  fizzbuzz: `for i in range(1, 16):
    if i % 15 == 0:
        print("FizzBuzz")
    elif i % 3 == 0:
        print("Fizz")
    elif i % 5 == 0:
        print("Buzz")
    else:
        print(i)
`,
  fib: `func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

for i in range(10):
    print(fib(i))
`,
  guess: `# 업다운 게임 (숫자 맞추기)
print("숫자 맞추기 게임을 시작합니다! (1 ~ 100)")
answer = random(1, 100)
found = false

for tries in range(1, 11):
    guess = int(input("숫자를 입력하세요: "))
    if guess == answer:
        print("정답입니다! 총", tries, "번 만에 맞혔어요.")
        found = true
        break
    elif guess < answer:
        print("UP! 정답은 더 큰 숫자예요.")
    else:
        print("DOWN! 정답은 더 작은 숫자예요.")

if not found:
    print("아쉽네요! 정답은", answer, "였습니다.")
`,
};

function byId<T extends HTMLElement>(id: string): T {
  const el = document.getElementById(id);
  if (!el) throw new Error(`missing #${id}`);
  return el as T;
}

function main(): void {
  const codeEl = byId<HTMLTextAreaElement>("code");
  const outputEl = byId<HTMLPreElement>("output");
  const runBtn = byId<HTMLButtonElement>("runBtn");
  const examplesEl = byId<HTMLSelectElement>("examples");
  const statusEl = byId<HTMLDivElement>("status");

  const loadExample = (key: string): void => {
    codeEl.value = EXAMPLES[key] ?? "";
  };
  loadExample("hello");
  examplesEl.addEventListener("change", () => loadExample(examplesEl.value));

  const run = (): void => {
    if (typeof __agor_run !== "function") {
      outputEl.textContent = "런타임이 아직 준비되지 않았어요. 잠시 후 다시 시도해 주세요.";
      return;
    }
    outputEl.textContent = __agor_run(codeEl.value);
  };
  runBtn.addEventListener("click", run);
  codeEl.addEventListener("keydown", (e: KeyboardEvent) => {
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      e.preventDefault();
      run();
    }
  });

  const go = new Go();
  statusEl.textContent = "Agor 런타임(WASM) 불러오는 중...";
  WebAssembly.instantiateStreaming(fetch("agor.wasm"), go.importObject)
    .then((result) => {
      go.run(result.instance);
      runBtn.disabled = false;
      runBtn.textContent = "▶ 실행 (Ctrl+Enter)";
      statusEl.textContent = "준비 완료. 코드를 실행해 보세요.";
    })
    .catch((err: unknown) => {
      statusEl.textContent = "WASM 로드 실패: " + String(err);
    });
}

main();
