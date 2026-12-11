package compiler
import ("testing";"agor/internal/bytecode";"agor/internal/parser")
func TestBitwiseFold(t *testing.T){
 p,e:=parser.Parse("x = ~(0xff & 0b1010) ^ (1 << 8)\n");if e!=nil{t.Fatal(e)};c,e:=Compile(p);if e!=nil{t.Fatal(e)}
 found:=false
 for _,i:=range c.Code{switch i.Op{case bytecode.OpBitAnd,bytecode.OpBitNot,bytecode.OpBitXor,bytecode.OpShl:t.Fatal("unfolded constant bit operation");case bytecode.OpConst:if c.Constants[i.A]==int64(-267){found=true}}}
 if !found{t.Fatal("missing folded value")}
}
func TestInvalidShiftNotFolded(t *testing.T){if _,ok:=foldBinary(bytecode.OpShl,int64(1),int64(64));ok{t.Fatal("invalid shift folded")}}
