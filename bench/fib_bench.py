import time


def fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)


if __name__ == "__main__":
    N = 40
    start = time.perf_counter()
    result = fib(N)
    elapsed = time.perf_counter() - start
    print(f"fib({N}) = {result}")
    print(f"elapsed: {elapsed} sec")
