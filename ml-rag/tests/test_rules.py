import csv
import unittest
from pathlib import Path
from tempfile import TemporaryDirectory

from dataset_generator.generate import ROOT, generate
from dataset_generator.models import ReceiverProfile
from dataset_generator.rules import compile_rules, make_profile

SOURCE = ROOT / "Data/customers_v2.csv"


class RulesTest(unittest.TestCase):
    def test_export(self):
        with TemporaryDirectory() as tmp:
            out = Path(tmp)
            summary = generate(SOURCE, out, 42)
            first = (out / "rules.jsonl").read_bytes()
            self.assertEqual(summary["documents"], 3 * summary["receivers"])
            generate(SOURCE, out, 42)
            self.assertEqual(first, (out / "rules.jsonl").read_bytes())
            generate(SOURCE, out, 43)
            self.assertNotEqual(first, (out / "rules.jsonl").read_bytes())

    def test_boundaries(self):
        with SOURCE.open(encoding="utf-8-sig") as file:
            profiles = [make_profile(row["customerID"], row["customerNameCode"], 42)
                        for row in csv.DictReader(file)]
        profiles.append(ReceiverProfile.model_validate_json((ROOT / "examples/receiver_profile.json").read_text("utf-8")))
        for p in profiles:
            rules = compile_rules(p)

            def check(event, action, **facts):
                self.assertEqual([r.action for r in rules if r.matches(event, **facts)],
                                 [] if action is None else [action], (p.receiver_id, event, facts))

            a, n, r = p.acceptance, p.notification, p.rescheduling
            start, end = -a.minutes_before_plan, a.minutes_after_plan
            second = 1 / 60
            for offset, result in [(start - second, a.early_arrival_action),
                                   (start, "accept_without_approval"),
                                   (end, "accept_without_approval"),
                                   (end + second, a.late_arrival_action)]:
                check("arrival", result, actual_offset_minutes=offset)
            if a.approval_grace_minutes is not None:
                limit = end + a.approval_grace_minutes
                check("arrival", "request_approval", actual_offset_minutes=limit)
                check("arrival", "refuse_current_visit", actual_offset_minutes=limit + second)
            check("first_forecast", None, delay_probability=0.85)
            threshold = end if n.trigger == "expected_after_close" else 0
            deadline = -n.advance_minutes
            check("first_forecast", None, expected_offset_minutes=threshold, known_offset_minutes=deadline)
            for delta, result in [(0, "notify_by_deadline"), (second, "notify_immediately")]:
                check("first_forecast", result, expected_offset_minutes=threshold + second,
                      known_offset_minutes=deadline + delta)
            for ack, repeated, delta, result in [(False, False, -second, None),
                                                  (False, False, 0, "repeat_notice_once"),
                                                  (True, False, 0, None), (False, True, 0, None)]:
                check("notice_followup", result, acknowledged=ack, repeated=repeated,
                      minutes_since_notice=n.escalate_after_minutes + delta)
            if r.allowed:
                cutoff = -r.min_notice_minutes
                check("change_request", "submit_for_confirmation", confirmed_changes=0,
                      request_offset_minutes=cutoff)
                check("change_request", "deny_late_request", confirmed_changes=0,
                      request_offset_minutes=cutoff + second)
                if r.max_changes is not None:
                    check("change_request", "deny_change_limit", confirmed_changes=r.max_changes,
                          request_offset_minutes=cutoff + second)
                check("change_pending", "keep_current_plan")
                check("change_confirmed", "apply_confirmed_plan")
            else:
                check("change_request", "deny_rescheduling")
            check("acceptance_refused", r.redelivery)
