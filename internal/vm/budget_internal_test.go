package vm
import ("testing";"sync/atomic";"sync")
func TestSharedBudgetAtomic(t *testing.T){
 b:=&atomic.Int64{};b.Store(1000);var count atomic.Int64;var wg sync.WaitGroup
 for i:=0;i<8;i++{wg.Add(1);go func(){defer wg.Done();for consumeBudget(b){count.Add(1)}}()};wg.Wait()
 if count.Load()!=1000||b.Load()!=-1{t.Fatal("incorrect shared budget")}
}
