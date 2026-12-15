package smsgate

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLocalizedMessages(t *testing.T){
	v:=messageValues{"Example",time.Date(2027,1,1,19,0,0,0,time.UTC),2,"TEST-REF"}
	for _,locale:=range []string{"en","nl","de","fr","es"}{
		for _,event:=range []string{"booking.created","booking.updated","booking.cancelled"}{
			message,err:=renderMessage(event,map[string]json.RawMessage{"smsLocale":json.RawMessage(`"`+locale+`"`)},v)
			if err!=nil || !strings.Contains(message,"Example") || !strings.Contains(message,"19:00") || !strings.Contains(message,"TEST-REF") || strings.ContainsAny(message,"{}"){
				t.Fatalf("%s %s: %q %v",locale,event,message,err)
			}
		}
	}
}

func TestCustomMessage(t *testing.T){
	v:=messageValues{"{guests} restaurant",time.Date(2027,1,1,19,0,0,0,time.UTC),3,"TEST"}
	config:=map[string]json.RawMessage{"smsLocale":json.RawMessage(`"nl"`),"confirmationTemplate":json.RawMessage(`"{restaurant}: tot {date} om {time}, {guests} personen!"`)}
	message,err:=renderMessage("booking.created",config,v)
	if err!=nil || message!="{guests} restaurant: tot 01-01-2027 om 19:00, 3 personen!" {t.Fatalf("%q %v",message,err)}
	for _,bad:=range []string{`"{unknown}"`,`"{date"`,`"{{date}}"`,`123`}{
		config["confirmationTemplate"]=json.RawMessage(bad)
		if _,err:=renderMessage("booking.created",config,v);err==nil{t.Fatalf("accepted %s",bad)}
	}
}
