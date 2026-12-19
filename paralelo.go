package tube

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// EmParalelo roda f(0..n-1) em min(n, NumCPU) goroutines, cada uma pegando o
// próximo índice livre. f tem de escrever só na posição i — não há lock aqui.
// Com n pequeno o custo de subir goroutine domina, então cai para sequencial.
func EmParalelo(n int, f func(i int)) {
	w := runtime.NumCPU()
	if w > n {
		w = n
	}
	if w <= 1 || n < 4 {
		for i := range n {
			f(i)
		}
		return
	}
	var prox atomic.Int64
	var wg sync.WaitGroup
	wg.Add(w)
	for range w {
		go func() {
			defer wg.Done()
			for {
				i := int(prox.Add(1)) - 1
				if i >= n {
					return
				}
				f(i)
			}
		}()
	}
	wg.Wait()
}
