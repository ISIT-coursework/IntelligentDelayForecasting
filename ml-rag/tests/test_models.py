import json
import unittest

from pydantic import ValidationError

from dataset_generator.generate import ROOT
from dataset_generator.models import Condition, ReceiverProfile, Rule
from dataset_generator.rules import compile_rules


class ModelsTest(unittest.TestCase):
    def setUp(self):
        self.example = json.loads((ROOT / "examples/receiver_profile.json").read_text("utf-8"))

    def test_round_trip(self):
        profile = ReceiverProfile.model_validate(self.example)
        self.assertEqual(profile.model_dump(exclude_none=True), self.example)
        for rule in compile_rules(self.example):
            self.assertEqual(Rule.model_validate_json(rule.model_dump_json()), rule)

    def test_invalid_profiles(self):
        for section, changes in [
            ("acceptance", {"minutes_after_plan": "15"}),
            ("acceptance", {"minutes_before_plan": 121}),
            ("acceptance", {"approval_grace_minutes": None}),
            ("acceptance", {"late_arrival_action": "refuse_current_visit", "approval_grace_minutes": 5}),
            ("notification", {"fallback_channel": "email"}),
            ("notification", {"advance_minutes": -1}),
            ("notification", {"unknown": 1}),
            ("rescheduling", {"allowed": False}),
            ("rescheduling", {"max_changes": 0}),
        ]:
            with self.subTest(section=section, changes=changes), self.assertRaises(ValidationError):
                compile_rules({**self.example, section: {**self.example[section], **changes}})

    def test_missing_request_parameters(self):
        for key in ("request_channel", "min_notice_minutes"):
            data = self.example["rescheduling"].copy()
            del data[key]
            with self.subTest(key=key), self.assertRaises(ValidationError):
                compile_rules({**self.example, "rescheduling": data})

    def test_invalid_conditions(self):
        for field, op, value in [("acknowledged", "=", 1), ("repeated", ">", False),
                                 ("confirmed_changes", "=", True), ("unknown", "=", 0)]:
            with self.subTest(field=field), self.assertRaises(ValidationError):
                Condition(field=field, operator=op, value=value)
