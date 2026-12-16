package smsgate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var deliveryPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var leasePattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Config is local to the agent. Gateway credentials and test recipient are never
// accepted from plugin payloads. Booking sends require a separate explicit opt-in.
type Config struct {
	Server        string `json:"server"`
	TokenFile     string `json:"tokenFile"`
	Gateway       string `json:"gateway"`
	GatewayUser   string `json:"gatewayUser"`
	PasswordFile  string `json:"passwordFile"`
	StateDir      string `json:"stateDir"`
	TestRecipient string `json:"testRecipient"`
	SendBookings  bool   `json:"sendBookings"`
}

type claim struct {
	DeliveryRef string    `json:"deliveryRef"`
	Lease       string    `json:"lease"`
	Expires     time.Time `json:"leaseExpiresAt"`
	Event       string    `json:"eventType"`
	Occurred    time.Time `json:"occurredAt"`
	Replay      bool      `json:"isReplay"`
	Payload     struct {
		Data struct {
			BookingID int    `json:"bookingId"`
			RestaurantID int `json:"restaurantId"`
			Name string      `json:"restaurantName"`
			Zone string      `json:"restaurantTimezone"`
			Date string      `json:"date"`
			Seats int        `json:"seats"`
			Ref string       `json:"bookingRef"`
		} `json:"data"`
	} `json:"payload"`
}

type outcome struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type booking struct {
	ID int `json:"id"`
	RestaurantID int `json:"restaurantId"`
	Ref string `json:"bookingRef"`
	Date string `json:"date"`
	Seats int `json:"seats"`
	Phone string `json:"customerPhone"`
	Cancelled bool `json:"isCancelled"`
 SmsOptIn bool `json:"smsOptIn"`
}

type Agent struct {
	cfg Config
	token string
	http *http.Client
	gateway *Client
	now func() time.Time
	nextJournalCleanup time.Time
 suppressionKey []byte
}

// NewAgent creates an outbound HTTPS pull agent. Keep exactly one instance per
// installed plugin, with a durable state directory on a local filesystem.
func NewAgent(cfg Config, token, password string) (*Agent, error) {
	u, err := url.Parse(cfg.Server)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("OpenResto server must be an HTTPS origin")
	}
	if token == "" || cfg.StateDir == "" || !e164.MatchString(cfg.TestRecipient) {
		return nil, errors.New("token, durable stateDir and international test recipient required")
	}
	if err := os.MkdirAll(cfg.StateDir, 0700); err != nil { return nil, errors.New("state directory unavailable") }
	info, err := os.Lstat(cfg.StateDir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("state directory must be private (0700)")
	}
	gw, err := New(cfg.Gateway, cfg.GatewayUser, password)
	if err != nil { return nil, err }
	key, err := loadSuppressionKey(cfg.StateDir)
 if err != nil {return nil, err}
 tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return &Agent{cfg:cfg, token:token, gateway:gw, now:time.Now, suppressionKey:key,
		http:&http.Client{Timeout:10*time.Second, Transport:tr,
			CheckRedirect:func(*http.Request, []*http.Request) error {return http.ErrUseLastResponse}}}, nil
}

func (a *Agent) request(ctx context.Context, method,path string, body, output any) (int,error) {
	var reader io.Reader
	if body != nil {
		b,err:=json.Marshal(body); if err!=nil {return 0,err}; reader=bytes.NewReader(b)
	}
	req,err:=http.NewRequestWithContext(ctx,method,strings.TrimRight(a.cfg.Server,"/")+path,reader)
	if err!=nil {return 0,errors.New("invalid server request")}
	req.Header.Set("X-API-Key",a.token)
	if body!=nil {req.Header.Set("Content-Type","application/json")}
	res,err:=a.http.Do(req)
	if err!=nil {return 0,errors.New("OpenResto connection failed")}
	defer res.Body.Close()
	if res.StatusCode==http.StatusNoContent {return res.StatusCode,nil}
	if res.StatusCode!=http.StatusOK {return res.StatusCode,fmt.Errorf("OpenResto HTTP %d",res.StatusCode)}
	if output!=nil {
		b,err:=io.ReadAll(io.LimitReader(res.Body,65537))
		if err!=nil || len(b)>65536 || json.Unmarshal(b,output)!=nil {return 0,errors.New("invalid OpenResto response")}
	}
	return res.StatusCode,nil
}

// The immutable attempt marker is fsynced before any SMS request. A crash or
// timeout after that point is ambiguous and never causes an automatic re-send.
// The marker contains no phone numbers, message text, tokens or passwords.
func (a *Agent) process(ctx context.Context,d claim,enabled bool, settings map[string]bool, config map[string]json.RawMessage) outcome {
	if !deliveryPattern.MatchString(d.DeliveryRef) {return outcome{"uncertain","invalid_delivery"}}
	path:=filepath.Join(a.cfg.StateDir,d.DeliveryRef)
	if b,err:=os.ReadFile(path+".result"); err==nil {
		var r outcome
		if json.Unmarshal(b,&r)==nil && (r.Status=="sent" || r.Status=="uncertain") {return r}
		return outcome{"uncertain","journal_unreadable"}
	} else if !os.IsNotExist(err) {return outcome{"uncertain","journal_unreadable"}}
	if _,err:=os.Lstat(path+".attempt"); err==nil {
		if d.Expires.After(a.now().Add(15*time.Second)) {
			if message,err:=a.gateway.Status(ctx,d.DeliveryRef); err==nil {
				return gatewayOutcome(message)
			}
		}
		return outcome{"uncertain","previous_attempt"}
	} else if !os.IsNotExist(err) {
		return outcome{"uncertain","journal_unreadable"}
	}
	if d.Replay {return outcome{"uncertain","manual_replay_not_supported"}}
	now:=a.now()
	if d.Occurred.IsZero() || d.Occurred.Before(now.Add(-15*time.Minute)) || d.Occurred.After(now.Add(time.Minute)) {
		return outcome{"sent","skipped_stale"}
	}
	if !d.Expires.After(now.Add(20*time.Second)) {return outcome{"retry","lease_too_short"}}
	phone,text:=a.cfg.TestRecipient,"OpenResto SMS gateway test"
	until:=d.Occurred.Add(15*time.Minute)
	if d.Event!="plugin.test" {
		if !enabled || !a.cfg.SendBookings || !settings[d.Event] {return outcome{"sent","skipped_disabled"}}
		switch d.Event {
		case "booking.created","booking.updated","booking.cancelled":
		default: return outcome{"sent","skipped_event"}
		}
		p:=d.Payload.Data
		if p.BookingID<=0 || p.RestaurantID<=0 || p.Ref=="" {return outcome{"uncertain","invalid_booking_event"}}
		var b booking
		status,err:=a.request(ctx,http.MethodGet,fmt.Sprintf("/api/bookings/%d",p.BookingID),nil,&b)
		if status==http.StatusNotFound {return outcome{"sent","skipped_missing_booking"}}
		if err!=nil || status!=http.StatusOK {return outcome{"retry","booking_lookup_failed"}}
		if b.ID!=p.BookingID || b.RestaurantID!=p.RestaurantID || b.Ref!=p.Ref {return outcome{"uncertain","booking_mismatch"}}
		eventDate,e1:=parseBookingDate(p.Date); currentDate,e2:=parseBookingDate(b.Date)
		if e1!=nil || e2!=nil {return outcome{"uncertain","invalid_booking_date"}}
		if !eventDate.Equal(currentDate) || b.Seats!=p.Seats || b.Cancelled!=(d.Event=="booking.cancelled") || !currentDate.After(now) {
			return outcome{"sent","skipped_superseded"}
		}
		if !b.SmsOptIn {return outcome{"sent","skipped_no_opt_in"}}
		if b.Phone=="" {return outcome{"sent","skipped_no_phone"}}
		if !e164.MatchString(b.Phone) {return outcome{"uncertain","invalid_phone"}}
		// Development trial: a booking can only send to the consenting local test number.
		if b.Phone!=a.cfg.TestRecipient {return outcome{"sent","skipped_test_recipient_only"}}
		zone,err:=time.LoadLocation(p.Zone)
		if err!=nil {return outcome{"uncertain","invalid_timezone"}}
		phone=b.Phone
		text,err=renderMessage(d.Event,config,messageValues{
			Restaurant:p.Name, Date:currentDate.In(zone), Seats:b.Seats, Reference:b.Ref,
		})
		if err!=nil {return outcome{"uncertain","invalid_message_template"}}
		if currentDate.Before(until) {until=currentDate}

	}
	suppressed,err:=a.checkSuppression(ctx,phone)
	if err!=nil {return outcome{"retry","sms_inbox_unavailable"}}
	if suppressed {return outcome{"sent","skipped_recipient_stop"}}

	if d.Event!="plugin.test" {
		var current struct { Enabled bool `json:"enabled"`; Config map[string]json.RawMessage `json:"config"` }
		if status,err:=a.request(ctx,http.MethodGet,"/api/plugins/v1/self",nil,&current); err!=nil || status!=http.StatusOK {
			return outcome{"retry","sms_enable_check_failed"}
		}
		eventSetting:=map[string]string{"booking.created":"sendConfirmation","booking.updated":"sendUpdate","booking.cancelled":"sendCancellation"}[d.Event]
		var eventEnabled bool
		if !current.Enabled || json.Unmarshal(current.Config[eventSetting],&eventEnabled)!=nil || !eventEnabled {
			return outcome{"sent","skipped_disabled"}
		}
	}

	if !until.After(a.now()) || !d.Expires.After(a.now().Add(15*time.Second)) {
		return outcome{"retry","lease_or_message_expiring"}
	}
	allowed,err:=reserveSend(a.cfg.StateDir,phone,a.now())
	if err!=nil {return outcome{"retry","send_budget_unavailable"}}
	if !allowed {return outcome{"sent","skipped_send_budget"}}
	if err:=writeNew(path+".attempt",[]byte("attempted\n")); err!=nil {
		if os.IsExist(err) {return outcome{"uncertain","previous_attempt"}}
		return outcome{"retry","journal_write_failed"}
	}
	if err:=syncDir(a.cfg.StateDir); err!=nil {return outcome{"uncertain","journal_sync_failed"}}
	m,err:=a.gateway.Submit(ctx,d.DeliveryRef,phone,text,until)
	r:=outcome{"uncertain","gateway_acceptance_unknown"}
	var submitErr submissionError
	if errors.As(err, &submitErr) {
		r.Reason = string(submitErr)
	}
	if err==nil {
		r=gatewayOutcome(m)
	}
	b,_:=json.Marshal(r)
	if err:=writeNew(path+".result",b); err!=nil {return outcome{"uncertain","journal_commit_failed"}}
	if err:=syncDir(a.cfg.StateDir); err!=nil {return outcome{"uncertain","journal_sync_failed"}}
	return r
}

func gatewayOutcome(message Message) outcome {
	state := strings.ToLower(message.State)
	switch state {
	case "pending", "processed", "sent", "delivered":
		// The shared pull protocol "sent" acknowledges gateway acceptance.
		return outcome{"sent", "gateway_" + state}
	case "failed":
		return outcome{"uncertain", "gateway_failed"}
	default:
		return outcome{"uncertain", "gateway_other_state"}
	}
}

func parseBookingDate(value string) (time.Time,error) {
	if t,err:=time.Parse(time.RFC3339Nano,value); err==nil {return t,nil}
	// The booking API stores UTC; older serializers may omit the UTC suffix.
	return time.Parse("2006-01-02T15:04:05.999999999",value)
}

func writeNew(path string,b []byte) error {
	f,err:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
	if err!=nil {return err}
	_,err=f.Write(b)
	if err==nil {err=f.Sync()}
	closeErr:=f.Close()
	if err!=nil {return err}
	return closeErr
}
func syncDir(path string) error {
	f,err:=os.Open(path); if err!=nil {return err}; defer f.Close()
	return f.Sync()
}

// Tick processes at most one leased event. No booking is blocked by this worker.
func (a *Agent) Tick(ctx context.Context) error {
	now := a.now()
	if !now.Before(a.nextJournalCleanup) {
		if err := pruneJournal(a.cfg.StateDir, now); err != nil {
			return errors.New("SMS journal maintenance failed")
		}
		a.nextJournalCleanup = now.Add(time.Hour)
	}

	var self struct {
		Transport string `json:"transport"`
		Enabled bool `json:"enabled"`
		Config map[string]json.RawMessage `json:"config"`
	}
	status,err:=a.request(ctx,http.MethodGet,"/api/plugins/v1/self",nil,&self)
	if err!=nil {return err}
	if status!=http.StatusOK || self.Transport!="pull" {return errors.New("not a pull plugin")}
	settings:=map[string]bool{}
	for event,key:=range map[string]string{"booking.created":"sendConfirmation","booking.updated":"sendUpdate","booking.cancelled":"sendCancellation"} {
		var value bool
		if json.Unmarshal(self.Config[key],&value)==nil {settings[event]=value}
	}
	var d claim
	status,err=a.request(ctx,http.MethodPost,"/api/plugins/v1/claim",struct{}{},&d)
	if err!=nil || status==http.StatusNoContent {return err}
	if !deliveryPattern.MatchString(d.DeliveryRef) || !leasePattern.MatchString(d.Lease) {return errors.New("invalid claim identity")}
	r:=a.process(ctx,d,self.Enabled,settings,self.Config)
	_,err=a.request(ctx,http.MethodPost,"/api/plugins/v1/result",struct{
		DeliveryRef string `json:"deliveryRef"`
		Lease string `json:"lease"`
		outcome
	}{d.DeliveryRef,d.Lease,r},nil)
	return err
}
