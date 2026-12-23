import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

SCRIPT = Path(__file__).with_name("ops-alert.py")
spec = importlib.util.spec_from_file_location("ops_alert", SCRIPT)
ops_alert = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ops_alert)


def report(**counts):
    return {check: {"check": check, "count": count, "oldest": "2026-01-02T03:04:05Z"} for check, count in counts.items()}


class Decide(unittest.TestCase):
    def runs(self, *reports, every=300):
        """What each run sends, without the counts."""
        state, sent = {}, []
        for i, found in enumerate(reports):
            state, lines = ops_alert.decide(state, found, 1_000_000 + i * every)
            sent.append([line.split(" (")[0] for line in lines])
        return sent

    def test_a_waiting_problem_is_told_once_and_when_it_clears(self):
        self.assertEqual(self.runs(report(), report(mail_waiting=1), report(mail_waiting=4), report()),
                         [[], ["mail_waiting"], [], ["mail_waiting cleared"]])

    def test_a_waiting_problem_is_repeated_after_a_day(self):
        found = report(refund_held=1)
        self.assertEqual(self.runs(found, found, found, every=13 * 3600), [["refund_held"], [], ["refund_held"]])

    def test_each_new_event_is_told_and_its_end_is_not(self):
        found = [report(payment_problem=n) for n in (1, 1, 2, 1)]
        self.assertEqual(self.runs(*found, report(), every=25 * 3600), [["payment_problem"], [], ["payment_problem"], [], []])

    def test_a_check_that_fails_briefly_is_not_told(self):
        self.assertEqual(self.runs(report(mail_waiting=1), None, None, report(mail_waiting=1)), [["mail_waiting"], [], [], []])

    def test_a_check_that_keeps_failing_is_told_once(self):
        told, works = ["The status check has failed 3 times in a row."], ["The status check works again."]
        self.assertEqual(self.runs(None, None, None, None, report()), [[], [], told, [], works])


class Run(unittest.TestCase):
    def test_an_alert_that_was_not_delivered_is_sent_again(self):
        received, status = [], [500]

        class Ntfy(BaseHTTPRequestHandler):
            def do_POST(self):
                received.append((self.path, self.headers["Authorization"], self.rfile.read(int(self.headers["Content-Length"])).decode()))
                self.send_response(status[0])
                self.end_headers()

            def log_message(self, *args):
                pass

        server = HTTPServer(("127.0.0.1", 0), Ntfy)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        environment = {**os.environ, "NTFY_URL": "http://127.0.0.1:%d/" % server.server_port, "NTFY_TOPIC": "test", "NTFY_TOKEN": "synthetic"}
        printed = json.dumps({"problems": list(report(mail_waiting=2).values())})
        with tempfile.TemporaryDirectory() as directory:
            command = [sys.executable, str(SCRIPT), directory + "/state.json", sys.executable, "-c", "print(%r)" % printed]
            codes = []
            for status[0] in (500, 200, 200):
                codes.append(subprocess.run(command, env=environment, capture_output=True).returncode)
        self.assertEqual(codes, [1, 0, 0])
        expected = ("/test", "Bearer synthetic", "mail_waiting (2): emails that should have gone out by now, oldest 2026-01-02T03:04:05Z")
        self.assertEqual(received, [expected, expected])


if __name__ == "__main__":
    unittest.main()
