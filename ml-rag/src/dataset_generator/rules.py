"""Synthetic receiving policies. All time offsets are in minutes relative to Planned_ETA."""
from random import Random
from typing import get_args

from dataset_generator.models import Category, Channel, Condition, ReceiverProfile, Rule

CHANNELS = get_args(Channel)
CATEGORIES = get_args(Category)


def make_profile(receiver_id: str, name: str, seed: int) -> ReceiverProfile:
    # Each receiver has an independent stream, even if the CSV is reordered.
    rng = Random(f"{seed}/{receiver_id}")
    late, advance = rng.choice([(0, 120), (10, 90), (15, 60), (30, 45), (60, 30)])
    acceptance = dict(minutes_before_plan=rng.choice([10, 15, 30, 60]),
                      minutes_after_plan=late,
                      early_arrival_action=rng.choice(["wait_until_open", "request_approval"]),
                      late_arrival_action=rng.choice(["request_approval", "refuse_current_visit"]))
    if acceptance["late_arrival_action"] == "request_approval":
        acceptance["approval_grace_minutes"] = rng.choice([30, 60, 120])
    primary, fallback = rng.sample(CHANNELS, 2)
    notification = dict(trigger=rng.choice(["expected_after_plan", "expected_after_close"]),
                        advance_minutes=advance, channel=primary, fallback_channel=fallback,
                        recipient=rng.choice(["receiving_desk", "warehouse_supervisor"]),
                        escalate_after_minutes=rng.choice([10, 15, 30]))
    change = dict(allowed=rng.random() < 0.75,
                  redelivery=rng.choice(["same_day_by_agreement", "next_workday_by_agreement",
                                         "new_booking_required"]))
    if change["allowed"]:
        change.update(request_channel=rng.choice(CHANNELS), max_changes=rng.choice([1, 2]),
                      min_notice_minutes=rng.choice([15, 30, advance]))
    return ReceiverProfile(
        schema_version="1.0", synthetic_policy=True, receiver_id=receiver_id,
        receiver_name=name, acceptance=acceptance, notification=notification,
        rescheduling=change,
    )


def compile_rules(profile: ReceiverProfile | dict) -> list[Rule]:
    profile = ReceiverProfile.model_validate(profile)
    rid = profile.receiver_id
    rules = []

    def add(category, code, event, action, *conditions, exception_of=None, **params):
        doc = f"{rid}-{category.upper()}"
        key = f"{doc}-{code}"
        if exception_of:
            exception_of.exceptions.append(key)
        rule = Rule(
            receiver_id=rid, document_id=doc, version="1.0", rule_id=key,
            category=category, event=event, action=action, parameters=params,
            conditions=[Condition(field=f, operator=op, value=v) for f, op, v in conditions],
            priority=2 if exception_of else 1, exceptions=[],
        )
        rules.append(rule)
        return rule

    a, n, r = profile.acceptance, profile.notification, profile.rescheduling
    start, end = -a.minutes_before_plan, a.minutes_after_plan
    actual = "actual_offset_minutes"
    add("acceptance", "EARLY", "arrival", a.early_arrival_action, (actual, "<", start))
    add("acceptance", "WINDOW", "arrival", "accept_without_approval",
        (actual, ">=", start), (actual, "<=", end))
    late = [(actual, ">", end)]
    if a.approval_grace_minutes is not None:
        limit = end + a.approval_grace_minutes
        late.append((actual, "<=", limit))
    base = add("acceptance", "LATE", "arrival", a.late_arrival_action, *late)
    if a.approval_grace_minutes is not None:
        add("acceptance", "EXPIRED", "arrival", "refuse_current_visit",
            (actual, ">", limit), exception_of=base)

    trigger = end if n.trigger == "expected_after_close" else 0
    expected = ("expected_offset_minutes", ">", trigger)
    deadline = -n.advance_minutes
    contact = dict(channel=n.channel, recipient=n.recipient)
    standard = add("notification", "NOTICE", "first_forecast", "notify_by_deadline",
                   expected, ("known_offset_minutes", "<=", deadline),
                   deadline_offset_minutes=deadline, **contact)
    add("notification", "URGENT", "first_forecast", "notify_immediately",
        expected, ("known_offset_minutes", ">", deadline), exception_of=standard, **contact)
    add("notification", "REPEAT", "notice_followup", "repeat_notice_once",
        ("acknowledged", "=", False), ("repeated", "=", False),
        ("minutes_since_notice", ">=", n.escalate_after_minutes),
        channel=n.fallback_channel, recipient=n.recipient)

    if r.allowed:
        cutoff = -r.min_notice_minutes
        eligible = []
        if r.max_changes is not None:
            eligible.append(("confirmed_changes", "<", r.max_changes))
        request = add("rescheduling", "REQUEST", "change_request", "submit_for_confirmation",
                      *eligible, ("request_offset_minutes", "<=", cutoff),
                      channel=r.request_channel)
        add("rescheduling", "CLOSED", "change_request", "deny_late_request",
            *eligible, ("request_offset_minutes", ">", cutoff), exception_of=request)
        if r.max_changes is not None:
            add("rescheduling", "LIMIT", "change_request", "deny_change_limit",
                ("confirmed_changes", ">=", r.max_changes), exception_of=request)
        add("rescheduling", "PENDING", "change_pending", "keep_current_plan")
        add("rescheduling", "CONFIRMED", "change_confirmed", "apply_confirmed_plan")
    else:
        add("rescheduling", "BLOCKED", "change_request", "deny_rescheduling")
    add("rescheduling", "REDELIVERY", "acceptance_refused", r.redelivery)
    return rules
