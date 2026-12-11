package builtins
import ("fmt";"math/bits";"agor/internal/vm")
func installBits(v *vm.VM){
 m:=vm.NewDict()
 add:=func(name string,n int,fn func([]int64)(any,error)){m.Set(name,&vm.Builtin{Name:"bits."+name,Fn:arity("bits."+name,n,n,func(args []any)(any,error){a:=make([]int64,len(args));for i,x:=range args{z,ok:=x.(int64);if !ok{return nil,fmt.Errorf("bits.%s requires int arguments",name)};a[i]=z};return fn(a)})})}
 for name,fn:=range map[string]func(uint64)int{"popcount":bits.OnesCount64,"clz":bits.LeadingZeros64,"ctz":bits.TrailingZeros64,"length":bits.Len64}{fn:=fn;add(name,1,func(a []int64)(any,error){return int64(fn(uint64(a[0]))),nil})}
 for name,fn:=range map[string]func(uint64)uint64{"reverse":bits.Reverse64,"byteswap":bits.ReverseBytes64}{fn:=fn;add(name,1,func(a []int64)(any,error){return int64(fn(uint64(a[0]))),nil})}
 add("rotl",2,func(a []int64)(any,error){return int64(bits.RotateLeft64(uint64(a[0]),int(a[1]%64))),nil})
 add("rotr",2,func(a []int64)(any,error){return int64(bits.RotateLeft64(uint64(a[0]),-int(a[1]%64))),nil})
 add("ushr",2,func(a []int64)(any,error){if a[1]<0||a[1]>=64{return nil,fmt.Errorf("shift count must be 0..63")};return int64(uint64(a[0])>>uint(a[1])),nil})
 for _,name:=range []string{"set","clear","toggle","test"}{name:=name;add(name,2,func(a []int64)(any,error){if a[1]<0||a[1]>=64{return nil,fmt.Errorf("bit index must be 0..63")};m:=uint64(1)<<uint(a[1]);x:=uint64(a[0]);switch name{case "set":return int64(x|m),nil;case "clear":return int64(x &^ m),nil;case "toggle":return int64(x^m),nil;default:return x&m!=0,nil}})}
 mask:=func(offset,width int64)(uint64,error){if offset<0||offset>64||width<0||width>64-offset{return 0,fmt.Errorf("invalid bit field")};if width==64{return ^uint64(0),nil};return (uint64(1)<<uint(width))-1,nil}
 add("extract",3,func(a []int64)(any,error){m,e:=mask(a[1],a[2]);if e!=nil{return nil,e};return int64((uint64(a[0])>>uint(a[1]))&m),nil})
 add("insert",4,func(a []int64)(any,error){m,e:=mask(a[2],a[3]);if e!=nil{return nil,e};if uint64(a[1]) &^ m !=0{return nil,fmt.Errorf("value does not fit bit field")};s:=uint(a[2]);return int64((uint64(a[0]) &^ (m<<s))|(uint64(a[1])<<s)),nil})
 add("bitset",1,func(a []int64)(any,error){return vm.NewBitset(a[0])})
 v.RegisterBuiltin("bits",m)
}
