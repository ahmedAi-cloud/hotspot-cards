package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type NDS struct {
	Path string
}

type ndsClient struct {
	MAC        string `json:"mac"`
	IP         string `json:"ip"`
	Token      string `json:"token"`
	State      string `json:"state"`
	SessionEnd string `json:"session_end"`
	SessionSt  string `json:"session_start"`
	Download   string `json:"download_this_session"`
	Upload     string `json:"upload_this_session"`
	Custom     string `json:"custom"`
}

type ndsList struct {
	Length  string               `json:"client_list_length"`
	Clients map[string]ndsClient `json:"clients"`
}

func (n *NDS) run(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, n.Path, args...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("ndsctl ماردش")
	}
	if err != nil {
		return string(out), fmt.Errorf("ndsctl %s: %v (%s)", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Auth authenticates a client. sessionMin 0 = unlimited, rates in kbps, quotas in kB.
// ndsctl بتاع openNDS بيتطابق مع الـMAC بحروف صغيرة بس جوه جدول عملائه — لو
// بعتناله الـMAC بحروف كبيرة (زي ما بنخزنه إحنا في الداتابيز) بيرجع
// "Client ... not found" حتى لو العميل متصل فعلاً. فبنحول لحروف صغيرة هنا بس،
// مكان واحد، قبل أي نداء فعلي لـndsctl auth/deauth.
func (n *NDS) Auth(mac string, sessionMin, upKbps, downKbps int, upQuotaKB, downQuotaKB int64, custom string) error {
	_, err := n.run("auth", strings.ToLower(mac),
		strconv.Itoa(sessionMin),
		strconv.Itoa(upKbps),
		strconv.Itoa(downKbps),
		strconv.FormatInt(upQuotaKB, 10),
		strconv.FormatInt(downQuotaKB, 10),
		custom,
	)
	return err
}

func (n *NDS) Deauth(mac string) error {
	_, err := n.run("deauth", strings.ToLower(mac))
	return err
}

func (n *NDS) Clients() (map[string]ndsClient, error) {
	out, err := n.run("json")
	if err != nil {
		return nil, err
	}
	start := strings.Index(out, "{")
	if start < 0 {
		return nil, errors.New("مفيش رد من ndsctl")
	}
	var l ndsList
	if err := json.Unmarshal([]byte(out[start:]), &l); err != nil {
		return nil, fmt.Errorf("رد ndsctl مش مفهوم: %v", err)
	}
	if l.Clients == nil {
		l.Clients = map[string]ndsClient{}
	}
	return l.Clients, nil
}

func atoiSafe(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		return 0
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		f, err2 := strconv.ParseFloat(s, 64)
		if err2 != nil {
			return 0
		}
		return int64(f)
	}
	return v
}
