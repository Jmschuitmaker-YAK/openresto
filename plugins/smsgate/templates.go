package smsgate

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type messageValues struct {
	Restaurant string
	Date time.Time
	Seats int
	Reference string
}

var templateKeys = map[string]string{
	"booking.created":"confirmationTemplate",
	"booking.updated":"updateTemplate",
	"booking.cancelled":"cancellationTemplate",
}

// The locale is chosen by the restaurant, not inferred from a guest's number.
var defaultTemplates = map[string][3]string{
	"en": {
		"{restaurant}: reservation confirmed for {date} {time}, {guests} guests. Ref: {reference}.",
		"{restaurant}: reservation updated for {date} {time}, {guests} guests. Ref: {reference}.",
		"{restaurant}: reservation cancelled for {date} {time}, {guests} guests. Ref: {reference}.",
	},
	"nl": {
		"{restaurant}: je reservering op {date} om {time} voor {guests} personen is bevestigd. Reserveringsnr: {reference}.",
		"{restaurant}: je reservering is gewijzigd naar {date} om {time}, voor {guests} personen. Reserveringsnr: {reference}.",
		"{restaurant}: je reservering op {date} om {time} is geannuleerd. Reserveringsnr: {reference}.",
	},
	"de": {
		"{restaurant}: Ihre Reservierung am {date} um {time} für {guests} Personen ist bestätigt. Nr: {reference}.",
		"{restaurant}: Ihre Reservierung wurde geändert: {date}, {time}, {guests} Personen. Nr: {reference}.",
		"{restaurant}: Ihre Reservierung am {date} um {time} wurde storniert. Nr: {reference}.",
	},
	"fr": {
		"{restaurant} : réservation confirmée le {date} à {time} pour {guests} personnes. Réf : {reference}.",
		"{restaurant} : réservation modifiée au {date} à {time} pour {guests} personnes. Réf : {reference}.",
		"{restaurant} : réservation annulée pour le {date} à {time}. Réf : {reference}.",
	},
	"es": {
		"{restaurant}: reserva confirmada el {date} a las {time} para {guests} personas. Ref: {reference}.",
		"{restaurant}: reserva modificada al {date} a las {time} para {guests} personas. Ref: {reference}.",
		"{restaurant}: reserva cancelada para el {date} a las {time}. Ref: {reference}.",
	},
}

var stopInstructions = map[string]string{
	"en": "Reply STOP to opt out.",
	"nl": "Antwoord STOP om af te melden.",
	"de": "STOP antworten zum Abmelden.",
	"fr": "Répondez STOP pour vous désabonner.",
	"es": "Responde STOP para darte de baja.",
}

var placeholderPattern = regexp.MustCompile(`\{[a-z]+\}`)

func configString(config map[string]json.RawMessage,key string)(string,error){
	raw,ok:=config[key]
	if !ok {return "",nil}
	var value string
	if err:=json.Unmarshal(raw,&value);err!=nil {return "",errors.New("invalid string setting")}
	return strings.TrimSpace(value),nil
}

func renderMessage(event string,config map[string]json.RawMessage,v messageValues)(string,error){
	_,ok:=templateKeys[event]
	if !ok {return "",errors.New("unsupported SMS event")}
	locale,err:=configString(config,"smsLocale")
	if err!=nil {return "",err}
	if locale=="" {locale="en"}
	defaults,ok:=defaultTemplates[locale]
	if !ok {return "",errors.New("unsupported SMS locale")}
	index:=map[string]int{"booking.created":0,"booking.updated":1,"booking.cancelled":2}[event]
	pattern:=defaults[index]

	dateFormat:="02-01-2006"
	if locale=="en" {dateFormat="2006-01-02"}
	values:=map[string]string{
		"{restaurant}":v.Restaurant,
		"{date}":v.Date.Format(dateFormat),
		"{time}":v.Date.Format("15:04"),
		"{guests}":strconv.Itoa(v.Seats),
		"{reference}":v.Reference,
	}
	for _,token:=range placeholderPattern.FindAllString(pattern,-1){
		if _,ok:=values[token];!ok {return "",errors.New("unknown SMS placeholder")}
	}
	if strings.ContainsAny(placeholderPattern.ReplaceAllString(pattern,""),"{}"){
		return "",errors.New("malformed SMS placeholder")
	}
	// Replace in one pass so values cannot inject additional template directives.
	message:=placeholderPattern.ReplaceAllStringFunc(pattern,func(token string)string{return values[token]})
	if strings.TrimSpace(message)=="" || utf8.RuneCountInString(message)>500 {
		return "",errors.New("invalid SMS message length")
	}
	return message+" "+stopInstructions[locale],nil
}
