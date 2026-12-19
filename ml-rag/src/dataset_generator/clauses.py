"""Russian source clauses for the three rule families in schema 1.0."""

TITLES = {
    "acceptance": "Порядок приёмки груза",
    "notification": "Уведомление об ожидаемом опоздании",
    "rescheduling": "Перенос визита и повторная доставка",
}
CHANNEL = {"phone": "по телефону", "email": "по электронной почте", "portal": "через портал"}
RECIPIENT = {"receiving_desk": "отдел приёмки", "warehouse_supervisor": "руководителя склада"}
ARRIVAL = {
    "wait_until_open": "водителю следует дождаться открытия окна",
    "request_approval": "следует запросить согласование приёмки",
    "refuse_current_visit": "в приёмке в рамках текущего визита следует отказать",
}
REDELIVERY = {
    "same_day_by_agreement": "согласовать повторную доставку на тот же день",
    "next_workday_by_agreement": "согласовать повторную доставку на следующий рабочий день",
    "new_booking_required": "оформить новое бронирование",
}


def before(minutes):
    return f"за {minutes} мин до планового времени" if minutes else "в плановое время"


def after(minutes):
    return f"через {minutes} мин после планового времени" if minutes else "в плановое время"


def clause(rule):
    code = rule["rule_id"].rsplit("-", 1)[1]
    action, params = rule["action"], rule["parameters"]
    values = {c["operator"]: c["value"] for c in rule["conditions"]}
    if code == "WINDOW":
        return "Окно приёмки", (
            f"Окно открывается {before(-values['>='])} и закрывается {after(values['<='])}. "
            "Обе границы включены. В пределах окна груз принимают без дополнительного согласования.")
    if code == "EARLY":
        return "Раннее прибытие", (
            f"Окно открывается {before(-values['<'])}. Если автомобиль прибыл раньше, {ARRIVAL[action]}.")
    if code in ("LATE", "EXPIRED"):
        delay = values[">"]
        start = f"с опозданием более чем на {delay} мин" if delay else "позже планового времени"
        end = f" Крайний срок прибытия для согласования — {after(values['<='])} включительно." if "<=" in values else ""
        heading = "Позднее прибытие" if code == "LATE" else "Истечение срока согласования"
        return heading, f"Если автомобиль прибыл {start}, {ARRIVAL[action]}.{end}"
    if code in ("NOTICE", "URGENT", "REPEAT"):
        contact = f"{RECIPIENT[params['recipient']]} {CHANNEL[params['channel']]}"
        if code == "REPEAT":
            return "Повторное уведомление", (
                f"Если с первой отправки прошло не менее {values['>=']} мин, подтверждение не получено "
                f"и повторного сообщения ещё не было, повторно уведомить {contact} один раз.")
        trigger, known = rule["conditions"]
        threshold = trigger["value"]
        target = f"с опозданием более чем на {threshold} мин" if threshold else "позже плана"
        deadline = before(-known["value"])
        intro = f"При первом прогнозе прибытия {target} срок уведомления наступает {deadline}."
        if code == "NOTICE":
            return "Срок уведомления", (
                f"{intro} Если прогноз получен до этого срока или точно в срок, уведомить {contact} "
                "не позднее указанного срока.")
        return "Срочное уведомление", f"{intro} Если прогноз получен после срока, немедленно уведомить {contact}."
    if code in ("REQUEST", "CLOSED"):
        limit = next((c["value"] for c in rule["conditions"] if c["field"] == "confirmed_changes"), None)
        intro = f"Если число подтверждённых переносов меньше {limit}, " if limit else ""
        deadline = before(-rule["conditions"][-1]["value"])
        subject = intro + "заявку" if intro else "Заявку"
        if code == "REQUEST":
            return "Подача заявки", (
                f"{subject} следует подать {CHANNEL[params['channel']]} на подтверждение. "
                f"Крайний срок подачи наступает {deadline}. Подача точно в срок допускается.")
        return "Просроченная заявка", (
            f"{subject}, поданную после срока, который наступает {deadline}, следует отклонить.")
    if code == "LIMIT":
        return "Лимит переносов", (
            f"Если число подтверждённых переносов не меньше {values['>=']}, "
            "заявку следует отклонить независимо от срока подачи.")
    if code == "REDELIVERY":
        return "Повторная доставка", f"После фактического отказа в приёмке следует {REDELIVERY[action]}."
    return {
        "BLOCKED": ("Запрет переноса", "Заявку на перенос текущего визита следует отклонить."),
        "PENDING": ("Ожидание решения", "До подтверждения переноса действует исходный план визита."),
        "CONFIRMED": ("Подтверждение переноса", "После подтверждения следует применять новый план визита."),
    }[code]
