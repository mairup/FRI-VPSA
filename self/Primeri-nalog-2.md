# Primeri programerskih nalog 2

Nabor dodatnih nalog za vajo vzporednega razmišljanja in uporabe sinhronizacijskih mehanizmov v jeziku Go (`chan`, `select`, `context`, `sync.WaitGroup`, `sync.Mutex`, `sync.RWMutex`, `sync.Cond`, `sync/atomic`).

> **Namig za preverjanje:** Vsako svojo rešitev večkrat poženite tudi z detektorjem tveganih stanj: `go run -race ...`.

---

## Naloga 1 — Prvi odziv brez uhajanja gorutin

Program hkrati poizvede pri `N` strežnikih (vsak potrebuje naključen čas za odgovor) in sprejme prvi odgovor, ki prispe, oziroma zaključi, če v `400 ms` ne prejme nobenega odgovora.

1. Pojasnite, kaj se zgodi s preostalimi gorutinami `fetch`, ko glavna gorutina prejme prvi odgovor ali ko poteče časovna omejitev. Zakaj v takem primeru govorimo o uhajanju gorutin (*angl. goroutine leak*)?
2. Program dopolnite s kontekstom (`context.WithTimeout`), stavkom `select` v funkciji `fetch` in čakalno skupino `sync.WaitGroup` tako, da:
   - ob prvem prejetem odgovoru ali ob poteku časa preostale gorutine `fetch` nemudoma prekinejo čakanje (namesto `time.Sleep` uporabite `time.After` ali `time.NewTimer` skupaj s `<-ctx.Done()`),
   - nobena gorutina ne obtiči pri pošiljanju v kanal `res` (tudi če `res` ostane brez medpomnilnika),
   - glavna gorutina pred zaključkom z `wg.Wait()` potrdi, da so se vse gorutine `fetch` zares zaključile.

```go
package main

import (
	"fmt"
	"math/rand/v2"
	"time"
)

const N = 5

func fetch(id int, res chan<- string) {
	delay := time.Duration(100+rand.IntN(900)) * time.Millisecond
	time.Sleep(delay)
	res <- fmt.Sprintf("strežnik %d (%v)", id, delay)
}

func main() {
	res := make(chan string)
	for i := range N {
		go fetch(i, res)
	}

	select {
	case msg := <-res:
		fmt.Println("Prejet prvi odgovor:", msg)
	case <-time.After(400 * time.Millisecond):
		fmt.Println("Časovna omejitev je potekla.")
	}
}
```

---

## Naloga 2 — Prenos med računi in smrtni objem

Imamo pet bančnih računov z začetnim stanjem `1000`. Deset gorutin sočasno opravlja naključne prenose med pari računov. Program se skoraj takoj obesi v smrtnem objemu (*angl. deadlock*).

1. Navedite **dva različna scenarija**, ki v spodnji kodi privedeta do smrtnega objema (eden vključuje dve gorutini, drugi pa že eno samo).
2. Popravite funkcijo `Transfer` tako, da:
   - do smrtnega objema nikoli ne pride,
   - prenosi med nepovezanimi pari računov (npr. `0 -> 1` in `2 -> 3`) še vedno lahko potekajo sočasno (torej **ne** uvedite ene globalne ključavnice za vse račune),
   - skupno stanje vseh računov na koncu vedno ostane `5000` in `go run -race` ne javi napak.

```go
package main

import (
	"fmt"
	"math/rand/v2"
	"sync"
)

type Account struct {
	id      int
	mu      sync.Mutex
	balance int
}

func Transfer(from, to *Account, amount int) {
	from.mu.Lock()
	defer from.mu.Unlock()
	to.mu.Lock()
	defer to.mu.Unlock()

	if from.balance >= amount {
		from.balance -= amount
		to.balance += amount
	}
}

func main() {
	accounts := make([]*Account, 5)
	for i := range accounts {
		accounts[i] = &Account{id: i, balance: 1000}
	}

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for range 1000 {
				a := rand.IntN(len(accounts))
				b := rand.IntN(len(accounts))
				Transfer(accounts[a], accounts[b], 10)
			}
		})
	}
	wg.Wait()

	total := 0
	for _, acc := range accounts {
		total += acc.balance
	}
	fmt.Println("Skupno stanje:", total)
}
```

---

## Naloga 3 — Predpomnilnik z bralno-pisalno ključavnico

Implementirati želimo varen predpomnilnik (*angl. cache*), pri katerem metoda `GetOrCompute(key, compute)` vrne že shranjeno vrednost za dani ključ, če pa ključa še ni v slovarju, izračuna vrednost s funkcijo `compute`, jo shrani in vrne.

1. Spodnji program se obesi takoj ob prvem klicu `GetOrCompute`. Pojasnite zakaj.
2. Če zgolj prestavimo `c.mu.RUnlock()` pred `c.mu.Lock()`, program sicer ne obvisi več, vendar se lahko `compute` za isti ključ izvede večkrat (`Število izračunov` je večje od `3`). Opišite prepletanje gorutin, ki privede do tega.
3. Popravite metodo `GetOrCompute` tako, da:
   - ob zadetku v predpomnilniku več bralcev še vedno bere sočasno (z `RLock`),
   - se funkcija `compute` za vsak ključ izvede **natančno enkrat** (`Število izračunov: 3`),
   - program prestane preverjanje z `go run -race`.

```go
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type Cache struct {
	mu   sync.RWMutex
	data map[string]int
}

func NewCache() *Cache {
	return &Cache{data: make(map[string]int)}
}

func (c *Cache) GetOrCompute(key string, compute func() int) int {
	c.mu.RLock()
	if v, ok := c.data[key]; ok {
		c.mu.RUnlock()
		return v
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v := compute()
	c.data[key] = v
	c.mu.RUnlock()
	return v
}

func main() {
	cache := NewCache()
	var computeCalls atomic.Int64
	keys := []string{"a", "b", "c"}

	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			for _, k := range keys {
				v := cache.GetOrCompute(k, func() int {
					computeCalls.Add(1)
					time.Sleep(20 * time.Millisecond)
					return len(k) * 42
				})
				if v != len(k)*42 {
					panic("napačna vrednost")
				}
			}
		})
	}
	wg.Wait()
	fmt.Println("Število izračunov:", computeCalls.Load())
}
```

---

## Naloga 4 — Varna zaustavitev proizvajalcev in porabnikov

Štirje proizvajalci ustvarjajo opravila in jih pošiljajo v kanal z medpomnilnikom `jobs`, trije porabniki pa opravila jemljejo iz kanala in jih obdelujejo. Po `500 ms` želimo sistem varno ustaviti tako, da se vsa opravila, ki so jih proizvajalci uspeli oddati, tudi obdelajo (`Proizvedeno == Obdelano`).

1. Program vsebuje **tri vrste napak**:
   - paniko ob zaustavitvi,
   - izgubo že oddanih opravil oziroma smrtni objem ob zaustavitvi,
   - tvegano stanje (*angl. data race*) pri števcih.

   Pojasnite vzrok za vsako izmed njih.
2. Program popravite tako, da se vedno varno zaključi brez panike in smrtnega objema, vedno izpiše enaki števili (`Proizvedeno == Obdelano`) in ne javi napak z `go run -race`.

```go
package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	jobs := make(chan int, 8)
	var produced, processed int

	var wgProd, wgCons sync.WaitGroup

	// 4 proizvajalci
	for id := range 4 {
		wgProd.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				default:
					produced++
					jobs <- id
					time.Sleep(10 * time.Millisecond)
				}
			}
		})
	}

	// 3 porabniki
	for range 3 {
		wgCons.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-jobs:
					time.Sleep(25 * time.Millisecond)
					processed++
				}
			}
		})
	}

	<-ctx.Done()
	close(jobs)
	wgProd.Wait()
	wgCons.Wait()

	fmt.Printf("Proizvedeno: %d, obdelano: %d\n", produced, processed)
}
```

---

## Naloga 5 — Večkratna pregrada s pogojno spremenljivko

S ključavnico in pogojno spremenljivko želimo implementirati pregrado (*angl. barrier*), ki omogoča večkratno uporabo v zanki: `N` gorutin izvaja `Rounds` rund, pri čemer nobena gorutina ne sme začeti runde `r + 1`, dokler vse gorutine ne zaključijo runde `r`.

1. Spodnji program se obesi že v prvi rundi. Pojasnite zakaj.
2. Zakaj težave **ni** dobro rešiti zgolj tako, da zanko `for b.count < b.n` nadomestimo z enkratnim klicem `b.cond.Wait()`? Opišite, kakšna težava lahko nastane pri večkratni uporabi pregrade, če hitra gorutina takoj vstopi v naslednjo rundo.
3. Popravite strukturo `Barrier` (npr. s števcem rund/generacij ali fazno zastavico), da bo pregrada zanesljivo delovala tudi za npr. `Rounds = 1000` in vedno ohranjala pravilen vrstni red rund.

```go
package main

import (
	"fmt"
	"sync"
)

const (
	N      = 5
	Rounds = 10
)

type Barrier struct {
	mu    sync.Mutex
	cond  *sync.Cond
	n     int
	count int
}

func NewBarrier(n int) *Barrier {
	b := &Barrier{n: n}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *Barrier) Wait() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.count++
	if b.count == b.n {
		b.count = 0
		b.cond.Broadcast()
	} else {
		for b.count < b.n {
			b.cond.Wait()
		}
	}
}

func main() {
	b := NewBarrier(N)
	var wg sync.WaitGroup

	for id := range N {
		wg.Go(func() {
			for r := range Rounds {
				fmt.Printf("gorutina %d -> runda %d\n", id, r)
				b.Wait()
			}
		})
	}
	wg.Wait()
}
```

---

## Naloga 6 — Omejena vrsta z eno pogojno spremenljivko

Omejeno vrsto (*angl. bounded queue*) smo namesto s kanalom implementirali s ključavnico in eno pogojno spremenljivko. Čeprav obe metodi (`Put` in `Get`) pogoj pravilno preverjata v zanki `for` in na koncu kličeta `Signal()`, se spodnji program obesi v smrtnem objemu.

1. Opišite konkretno zaporedje dogodkov (zadostujeta 2 proizvajalca in 2 porabnika pri kapaciteti `1`), ki privede do tega, da zaspijo vse gorutine.
2. Program popravite z uporabo **dveh ločenih pogojnih spremenljivk** (`notFull` in `notEmpty`) ter pojasnite, zakaj je ta rešitev učinkovitejša od tega, da bi v obstoječi kodi zgolj zamenjali `Signal()` z `Broadcast()`.

```go
package main

import (
	"fmt"
	"sync"
)

type BoundedQueue struct {
	mu   sync.Mutex
	cond *sync.Cond
	buf  []int
	cap  int
}

func NewBoundedQueue(capacity int) *BoundedQueue {
	q := &BoundedQueue{cap: capacity}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *BoundedQueue) Put(v int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.buf) == q.cap {
		q.cond.Wait()
	}
	q.buf = append(q.buf, v)
	q.cond.Signal()
}

func (q *BoundedQueue) Get() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.buf) == 0 {
		q.cond.Wait()
	}
	v := q.buf[0]
	q.buf = q.buf[1:]
	q.cond.Signal()
	return v
}

func main() {
	q := NewBoundedQueue(1)
	var wg sync.WaitGroup

	// 4 proizvajalci, vsak vstavi 1000 elementov
	for range 4 {
		wg.Go(func() {
			for i := range 1000 {
				q.Put(i)
			}
		})
	}

	// 4 porabniki, vsak prebere 1000 elementov
	for range 4 {
		wg.Go(func() {
			for range 1000 {
				q.Get()
			}
		})
	}

	wg.Wait()
	fmt.Println("Končano!")
}
```

---

## Naloga 7 — Vzporedno štetje praštevil brez ključavnic (delavski bazen)

Spodnji program prešteje praštevila na intervalu `[2, MaxN]`. Čeprav vrne pravilen rezultat (`17984`), je njegova zasnova za vzporedno izvajanje zelo slaba: zažene skoraj `200.000` gorutin in vse gorutine tekmujejo za eno samo ključavnico `mu`.

1. Program preoblikujte v **delavski bazen (*angl. worker pool*)** brez kakršnekoli ključavnice (`sync.Mutex`):
   - zaženite natanko `Workers` delavskih gorutin, ki prek kanala `jobs` prejemajo intervale (bloke) števil `struct{ start, end int }` velikosti npr. `500`,
   - vsak delavec šteje praštevila v svoji lokalni spremenljivki in po zaprtju kanala `jobs` pošlje svojo delno vsoto v kanal `results`,
   - glavna gorutina sešteje delne vsote vseh delavcev in izpiše skupno število praštevil (`17984`).
2. Premislite in (neobvezno) izmerite z `time.Since`:
   - zakaj je pošiljanje blokov po `500` števil prek kanala občutno hitrejše od pošiljanja vsakega posameznega števila posebej?
   - zakaj so manjši bloki v kanalu (`jobs`) boljši za uravnoteženje obremenitve (*angl. load balancing*) kot preprosta statična delitev intervala `[2, MaxN]` na 4 enako velike kose?

```go
package main

import (
	"fmt"
	"sync"
)

const (
	MaxN    = 200_000
	Workers = 4
)

func isPrime(n int) bool {
	if n < 2 {
		return false
	}
	for d := 2; d*d <= n; d++ {
		if n%d == 0 {
			return false
		}
	}
	return true
}

func main() {
	var mu sync.Mutex
	var wg sync.WaitGroup
	count := 0

	for n := 2; n <= MaxN; n++ {
		wg.Go(func() {
			if isPrime(n) {
				mu.Lock()
				count++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	fmt.Println("Število praštevil:", count)
}
```
