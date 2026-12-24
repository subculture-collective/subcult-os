#!/usr/bin/env python3
"""Send an alert when ops-status starts or stops reporting a problem.

usage: ops-alert.py STATE_FILE COMMAND [ARGUMENT...]

COMMAND prints the ops-status report. Alerts go to an ntfy server: NTFY_URL is its
address, NTFY_TOPIC the topic and NTFY_TOKEN an optional token. Without NTFY_URL the
alert is only printed. Run it every few minutes; see docs/runbooks/operator-alerts.md.
"""
import json
import os
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

# These clear by themselves.
WAITING = {
    "mail_waiting": "emails that should have gone out by now",
    "announcement_waiting": "announcements that are due but were not sent",
    "checkout_unsettled": "checkouts that ended without an answer from Stripe",
    "refund_unanswered": "refunds that Stripe has not answered",
    "refund_held": "refunds that Stripe has held for more than 3 days",
    "unlink_waiting": "unlinked AT Protocol accounts that still have access",
    "sign_in_failures": "failed sign-ins in the last hour, more than usual",
    "projection_behind": "the copy of public AT Protocol records is more than an hour behind",
}
# These happened, so a new one is news and an old one is not.
HAPPENED = {
    "mail_given_up": "emails given up in the last 2 days",
    "announcement_undelivered": "announcement messages in the last 2 days that Backline or listmonk did not confirm",
    "payment_problem": "payment problems in the last 7 days",
}
UNREADABLE_RUNS = 3  # A release stops the API for a minute.
REMIND_AFTER = 24 * 60 * 60


def read(command):
    try:
        result = subprocess.run(command, capture_output=True, text=True, timeout=60)
        return {p["check"]: p for p in json.loads(result.stdout)["problems"]} if result.returncode == 0 else None
    except (OSError, ValueError, KeyError, TypeError, subprocess.TimeoutExpired):
        return None


def decide(state, report, now):
    """Return the new state and the lines to send."""
    before, unread, sent = state.get("counts", {}), state.get("unread", 0), state.get("sent", 0)
    if report is None:
        lines = ["The status check has failed %d times in a row." % UNREADABLE_RUNS] if unread + 1 == UNREADABLE_RUNS else []
        return {"counts": before, "unread": unread + 1, "sent": now if lines else sent}, lines

    lines = ["The status check works again."] if unread >= UNREADABLE_RUNS else []
    counts = {check: problem["count"] for check, problem in report.items()}
    remind = now - sent >= REMIND_AFTER
    for check, count in counts.items():
        is_news = count > before.get(check, 0) if check in HAPPENED else check not in before or remind
        if is_news:
            text = {**WAITING, **HAPPENED}.get(check, "see the runbook")
            lines.append("%s (%d): %s, oldest %s" % (check, count, text, report[check]["oldest"]))
    lines += ["%s cleared" % check for check in before if check not in counts and check not in HAPPENED]
    return {"counts": counts, "unread": 0, "sent": now if lines else sent}, lines


def send(lines):
    message = "\n".join(lines)
    print(message)
    if not os.environ.get("NTFY_URL"):
        return
    headers = {"Title": "Subcult OS", "User-Agent": "subcult-os-ops-alert"}
    if os.environ.get("NTFY_TOKEN"):
        headers["Authorization"] = "Bearer " + os.environ["NTFY_TOKEN"]
    address = os.environ["NTFY_URL"].rstrip("/") + "/" + os.environ["NTFY_TOPIC"]
    urllib.request.urlopen(urllib.request.Request(address, data=message.encode(), headers=headers), timeout=20).read()


def main():
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    path = Path(sys.argv[1])
    state = json.loads(path.read_text()) if path.exists() else {}
    state, lines = decide(state, read(sys.argv[2:]), int(time.time()))
    if lines:
        send(lines)  # When this fails, the state stays and the next run sends it.
    path.write_text(json.dumps(state) + "\n")


if __name__ == "__main__":
    main()
