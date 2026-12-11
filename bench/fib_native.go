
package main

import (
    "fmt"
    "time"
)

func fib(n int) int64 {
    if n < 2 {
        return int64(n)
    }
    return fib(n-1) + fib(n-2)
}

func main() {
    start := time.Now()
    result := fib(40)
    elapsed := time.Since(start)

    fmt.Println("fib(40) =", result)
    fmt.Println("elapsed:", elapsed)
}
