#!/usr/bin/env python3
import json, sys, time, os
STATE = "/tmp/stub/clients.json"
LOG = "/tmp/stub/calls.log"
def load():
    if os.path.exists(STATE):
        return json.load(open(STATE))
    return {}
def save(d):
    json.dump(d, open(STATE, "w"))
args = sys.argv[1:]
cmd = args[0] if args else ""
d = load()
if cmd == "json":
    clients = {}
    for mac, c in d.items():
        clients[mac] = {"mac": mac, "ip": c["ip"], "client_type": "cpd_can",
                        "session_start": str(c["start"]), "session_end": "null",
                        "last_active": str(int(time.time())), "token": "tok",
                        "state": "Authenticated", "custom": "none",
                        "download_rate_limit_threshold": "null", "download_quota": "null",
                        "upload_quota": "null",
                        "download_this_session": str(c["down"]), "download_session_avg": "0.00",
                        "upload_this_session": str(c["up"]), "upload_session_avg": "0.00"}
    print(json.dumps({"client_list_length": str(len(clients)), "clients": clients,
                      "trusted_list_length": "0", "trusted": []}, indent=1))
elif cmd == "auth":
    mac = args[1]
    open(LOG, "a").write("AUTH " + " ".join(args[1:]) + "\n")
    d[mac] = {"ip": "10.5.50.12", "start": int(time.time()), "down": 0, "up": 0}
    save(d)
    print("OK")
elif cmd == "deauth":
    mac = args[1]
    open(LOG, "a").write("DEAUTH " + mac + "\n")
    d.pop(mac, None)
    save(d)
    print("OK")
elif cmd == "setusage":
    mac, down, up = args[1], int(args[2]), int(args[3])
    if mac in d:
        d[mac]["down"] = down
        d[mac]["up"] = up
        save(d)
    print("OK")
elif cmd == "addclient":
    mac = args[1]
    d[mac] = {"ip": "10.5.50.12", "start": int(time.time()), "down": 0, "up": 0}
    save(d)
    print("OK")
else:
    print("unknown", cmd)
    sys.exit(1)
