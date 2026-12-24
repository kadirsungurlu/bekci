package check
import ("context";"encoding/json";"os";"strings";"testing")
func TestYBGercek(t *testing.T){
 for _,c:=range strings.Split(os.Getenv("YC"),"|"){
  raw,err:=yugabyteChecker{}.Normalize(json.RawMessage(c)); if err!=nil{t.Fatal(err)}
  t.Logf("%s => %+v",c,yugabyteChecker{}.Check(context.Background(),raw))}}
