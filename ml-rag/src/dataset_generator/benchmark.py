"""Generate and verify a reproducible offline benchmark for the v1 draft snapshot."""
import argparse
import hashlib
import json
from collections import Counter, defaultdict
from pathlib import Path

from dataset_generator.audit import CORPUS, audit
from dataset_generator.batch import atomic_write
from dataset_generator.clauses import CHANNEL, RECIPIENT, REDELIVERY
from dataset_generator.documents import jsonl


def clock(minutes):
    return f"{minutes // 60:02d}:{minutes % 60:02d}"


def scenarios(r, i):
    """Use separate fictional visits. Offsets are measured from each visit's plan."""
    plan = 8 * 60 + i * 15

    def variant(*options):
        return options[i % len(options)]

    def at(offset):
        return clock(plan + offset)

    def value(code, number=0):
        return r[code]["conditions"][number]["value"]

    def contact(code):
        params = r[code]["parameters"]
        return f"{RECIPIENT[params['recipient']]} {CHANNEL[params['channel']]}"

    start, end = value("WINDOW"), value("WINDOW", 1)
    version = r["WINDOW"]["version"]
    yield ("window", "version-aware",
           variant(f"По версии {version} при плане на {at(0)} с какого и до какого времени груз примут без согласования?",
                   f"Разгрузка намечена на {at(0)}. Укажите обе границы окна по редакции {version}.",
                   f"Сверяюсь с версией {version}. Когда можно приехать без отдельного согласования, если запись на {at(0)}?"),
           f"С {at(start)} до {at(end)} включительно.", ["WINDOW"])

    early = start - (5, 10, 20)[i % 3]
    question = ("Водитель уже у ворот. Как ему поступить?",
                "Машина на месте раньше срока. Что делать с приёмкой?",
                "Как действовать диспетчеру при таком раннем приезде?")[i % 3]
    action = ("Водителю следует дождаться открытия окна"
              if r["EARLY"]["action"] == "wait_until_open" else "Следует запросить согласование приёмки")
    yield ("early", "semantic", f"План на {at(0)}, машина прибыла в {at(early)}. {question}",
           f"Окно откроется в {at(start)}. {action}.", ["EARLY"])

    last = value("EXPIRED") if "EXPIRED" in r else end
    if "EXPIRED" in r:
        result = "Нужно запросить согласование. Это последний допустимый момент для такого прибытия."
        codes = ["LATE"]
    else:
        result = "Груз принимают без согласования. Момент закрытия входит в окно."
        codes = ["WINDOW"]
    yield ("boundary", "conditional",
           variant(f"Рейс назначен на {at(0)}. Машина прибыла ровно в {at(last)}. Каков порядок приёмки?",
                   f"Плановое время — {at(0)}, фактическое — {at(last)}. Нужно ли согласование или уже надо отказать?",
                   f"Водитель отметился в {at(last)} при записи на {at(0)}. Можно ли принять груз и на каких условиях?"),
           result, codes)

    refusal = "EXPIRED" if "EXPIRED" in r else "LATE"
    delivery = REDELIVERY[r["REDELIVERY"]["action"]]
    yield ("refusal", "multi-hop",
           variant(f"Вместо {at(0)} автомобиль прибыл в {at(last + 1)}. Как решить вопрос о приёмке "
                   "и что предпринять после фактического отказа?",
                   f"Водитель приехал в {at(last + 1)} при плане на {at(0)}. Есть ли ещё возможность согласовать "
                   "приёмку? Как организовать новый заезд в случае отказа?",
                   f"Запись на {at(0)}, на месте были в {at(last + 1)}. Правомерен ли по регламенту отказ "
                   "и какой порядок повторной доставки после него?"),
           f"В рамках текущего визита следует отказать в приёмке. После фактического отказа нужно {delivery}.",
           [refusal, "REDELIVERY"])

    deadline = value("NOTICE", 1)
    forecast = value("NOTICE") + 10
    wait = value("REPEAT", 2)
    yield ("notice", "factoid",
           variant(f"План на {at(0)}. В {at(deadline - 10)} водитель впервые сообщил, что ожидает прибытия "
                   f"в {at(forecast)}. Кого, как и до какого времени предупредить?",
                   f"Первая оценка пришла в {at(deadline)}. Ожидаем машину в {at(forecast)} вместо {at(0)}. "
                   "Укажите адресата, канал и крайний срок сообщения.",
                   f"К {at(0)} не успеваем, ожидаем прибытия к {at(forecast)}. Узнали об этом в {at(deadline - 15)}. "
                   "Кому и каким способом передать информацию? Какой крайний срок?"),
           f"Уведомить {contact('NOTICE')} не позднее {at(deadline)}.", ["NOTICE"])

    yield ("urgent", "exception",
           variant(f"Визит назначен на {at(0)}. Только в {at(deadline + 5)} стало известно, что машина ожидается "
           f"в {at(forecast)}. Когда и как предупредить получателя? Что делать, если через {wait} мин "
           "после отправки подтверждения нет и повторов ещё не было?",
                   f"Первая новость в {at(deadline + 1)} — при плане на {at(0)} ждём машину в {at(forecast)}. "
                   f"Кому, когда и как сообщить об этом? Если первое сообщение осталось без ответа "
                   f"уже {wait} мин и мы его не дублировали, что делать?"),
           f"Немедленно уведомить {contact('URGENT')}. При отсутствии подтверждения через {wait} мин "
           f"один раз повторно уведомить {contact('REPEAT')}.", ["URGENT", "REPEAT"])

    if "REQUEST" in r:
        limit, cutoff = value("REQUEST"), value("REQUEST", 1)
        channel = CHANNEL[r["REQUEST"]["parameters"]["channel"]]
        yield ("change", "conditional",
               variant(f"Визит в {at(0)} ещё не переносили. Можно ли в {at(cutoff)} запросить перенос "
               f"на {at(60)}, каким способом и какой план применять до и после подтверждения?",
                       f"Сейчас {at(cutoff)}. Хотим впервые сдвинуть запись с {at(0)} на {at(60)}. "
                       "Ещё успеваем? Как направить заявку и в какой момент изменится план?"),
               f"Да, заявку можно подать {channel} точно в срок. Пока подтверждения нет, действует план "
               f"на {at(0)}. После подтверждения переноса на {at(60)} действует новое время.",
               ["REQUEST", "PENDING", "CONFIRMED"])
        yield ("limits", "exception",
               variant(f"Две независимые заявки на визиты с планом на {at(0)}. Первую подали в {at(cutoff + 1)} "
               f"без предыдущих переносов. Вторую подали в {at(cutoff - 10)}, число уже подтверждённых "
               f"переносов по этому визиту — {limit}. Как решить по каждой заявке?",
                       f"Обе машины записаны на {at(0)}. Для первой перенос запросили в {at(cutoff + 1)} впервые. "
                       f"Для второй запрос поступил в {at(cutoff - 10)}, а число подтверждённых переносов равно {limit}. "
                       "Можно ли одобрить эти заявки и почему?"),
               f"Обе отклонить. Первую подали позже {at(cutoff)}. По второй исчерпан лимит "
               f"подтверждённых переносов ({limit}), поэтому время подачи уже не влияет на решение.",
               ["CLOSED", "LIMIT"])
    else:
        yield ("blocked", "semantic",
               f"Машина записана на {at(0)}. Можно ли заранее сдвинуть этот визит на {at(30)}?",
               "Заявку на перенос текущего визита следует отклонить.", ["BLOCKED"])
        yield ("repeat", "factoid",
               f"Первое уведомление ушло в {at(-60)}. Подтверждения и повторов нет. "
               "С какого времени можно продублировать сообщение и по какому каналу?",
               f"С {at(-60 + wait)} один раз повторно уведомить {contact('REPEAT')}.", ["REPEAT"])

    unknown = (
        ("какой штраф в рублях предусмотрен за опоздание?", "размер штрафа"),
        ("какой номер ворот выделят для выгрузки?", "номер ворот"),
        ("сколько минут займёт сама разгрузка?", "длительность разгрузки"),
        ("кто оплатит простой автомобиля?", "плательщик за простой"),
        ("сколько стоит повторная доставка?", "стоимость повторной доставки"),
    )[i % 5]
    yield ("unknown", "unanswerable", f"Для визита на {at(0)} {unknown[0]}",
           f"В документах получателя отсутствуют сведения по этому вопросу ({unknown[1]}).", [])
    if i % 3 == 0:
        question = (f"План на {at(0)}, риск опоздания {65 + i}%. "
                    "Мы выйдем за пределы окна? Уже пора уведомлять получателя?")
        clarification = ("Вероятность опоздания не показывает его длительность. Уточните ожидаемое "
                         "время прибытия и когда впервые стало известно об отклонении.")
    elif i % 3 == 1:
        question = f"По визиту на {at(0)} нет ответа. Как действовать дальше?"
        clarification = "Уточните, ждёте ли вы подтверждения уведомления или решения по заявке на перенос."
    else:
        question = f"Визит на {at(0)}. Водитель говорит, что не успевает. Что теперь делать?"
        clarification = ("Уточните, машина уже прибыла или речь о прогнозе. Нужны фактическое время "
                         "прибытия либо ожидаемое время и момент получения прогноза.")
    yield ("clarify", "ambiguous", question, clarification, [])


def build(root):
    rules, summary = audit(root)
    groups = defaultdict(dict)
    for rule in rules:
        code = rule["rule_id"].rsplit("-", 1)[1]
        group = groups[rule["receiver_id"]]
        if code in group or rule["version"] != "1.0":
            raise ValueError(rule["rule_id"])
        group[code] = rule

    queries, answers, qrels = [], [], []
    for i, (rid, group) in enumerate(sorted(groups.items())):
        for name, kind, query, answer, codes in scenarios(group, i):
            qid = "q-" + hashlib.sha256(f"{rid}/{name}".encode()).hexdigest()[:16]
            context = dict(receiver_id=rid, scope="offline_draft", version="1.0")
            queries.append(dict(query_id=qid, query=query, query_type=kind, context=context))
            sources = [group[c] for c in codes]
            docs = list(dict.fromkeys(r["document_id"] for r in sources))
            ids = [r["rule_id"] for r in sources]
            if (not query.strip() or not answer.strip() or len(set(ids)) != len(ids)
                    or bool(ids) == (kind in ("ambiguous", "unanswerable"))
                    or (kind == "multi-hop" and len(docs) < 2)):
                raise ValueError(qid)
            answers.append(dict(query_id=qid, answer=answer, answerable=bool(ids),
                                relevant_document_ids=docs, relevant_rule_ids=ids))
            for r in sources:
                qrels.append(dict(query_id=qid, document_id=r["document_id"], version=r["version"],
                                  rule_id=r["rule_id"], relevance=1))

    for field in ("query_id", "query"):
        if len({q[field] for q in queries}) != len(queries):
            raise ValueError(f"Дубликат {field}")
    if {r["rule_id"] for r in rules} != {q["rule_id"] for q in qrels}:
        raise ValueError("Не все правила покрыты вопросами")
    manifest = dict(**summary, generator="logistics_templates_v1", scope="offline_draft",
                    queries=len(queries), answerable=sum(a["answerable"] for a in answers),
                    qrels=len(qrels), types=Counter(q["query_type"] for q in queries))
    return {"queries.jsonl": jsonl(queries), "answers.jsonl": jsonl(answers),
            "qrels.jsonl": jsonl(qrels),
            "manifest.json": json.dumps(manifest, indent=2, ensure_ascii=False) + "\n"}


def run(root, check=False):
    files = build(root)
    for name, text in files.items():
        path = root / "benchmark" / name
        if check:
            if path.read_text("utf-8") != text:
                raise ValueError(f"Файл отличается от эталона — {path}")
        else:
            atomic_write(path, text)
    return files["manifest.json"]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=CORPUS)
    parser.add_argument("--check", action="store_true")
    print(run(**vars(parser.parse_args())))
