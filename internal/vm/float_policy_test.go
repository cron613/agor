package vm
import ("testing";"agor/internal/bytecode")
func TestNoFloatConstant(t *testing.T){
 c:=bytecode.NewChunk();c.AddConstant(1.5)
 v:=New();v.DisableFloat=true
 err:=v.Run(c);r,ok:=err.(*RuntimeError);if !ok||r.Kind!=ErrorFloatDisabled{t.Fatalf("expected float policy error, got %v",err)}
}
