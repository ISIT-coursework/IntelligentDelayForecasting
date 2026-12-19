"""Generate one selectable-text PDF per draft using its original metadata."""
import argparse
import json
from pathlib import Path

from reportlab.lib import colors
from reportlab.lib.pagesizes import A4
from reportlab.lib.utils import simpleSplit
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.pdfgen.canvas import Canvas

from rag.ingestion import documents, sections

WIDTH, HEIGHT = A4


def render(doc, path):
    pdf = Canvas(str(path), pagesize=A4, invariant=True)
    pdf.setTitle(doc.title)
    pdf.setAuthor("RegulationsRAG")
    y = HEIGHT - 48

    def write(line, size=10, color="#1F3345", gap=5):
        nonlocal y
        lines = simpleSplit(line, "Regular", size, WIDTH-96)
        if y - len(lines)*(size+4) < 48:
            pdf.showPage()
            y = HEIGHT - 48
        pdf.setFillColor(colors.HexColor(color))
        pdf.setFont("Regular", size)
        for item in lines:
            pdf.drawString(48, y, item)
            y -= size + 4
        y -= gap

    write("УЧЕБНЫЙ СИНТЕТИЧЕСКИЙ ДОКУМЕНТ    /    ЧЕРНОВИК", 9, "#9B471D")
    write(doc.title, 17)
    write(f"{doc.receiver_name} ({doc.recipient_id})", 11)
    write(f"{doc.document_id}   /   Версия {doc.version}   /   Срок действия не установлен", 9)
    write("Условия вымышлены. Решение принимает диспетчер по отдельному посещению.", 9)
    for headings, body in sections(doc):
        write(headings[-1], 12, "#006C66")
        for paragraph in body.split("\n\n"):
            if paragraph.startswith("Код положения"):
                write(paragraph.replace("`", ""), 8, "#52677D", 10)
            else:
                write(paragraph)
    pdf.save()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--font", type=Path, required=True)
    parser.add_argument("--out", type=Path, default=Path("data/pdf"))
    args = parser.parse_args()
    args.out.mkdir(exist_ok=True, parents=True)
    pdfmetrics.registerFont(TTFont("Regular", str(args.font)))
    with (args.out/"metadata.jsonl").open("w", encoding="utf-8") as file:
        for doc in documents(Path("data/raw")):
            if doc.status != "draft" or not doc.synthetic_policy:
                raise ValueError(doc.document_id)
            path = args.out / Path(doc.source_path).with_suffix(".pdf").name
            render(doc, path)
            meta = doc.model_dump(mode="json", exclude={"source_path", "text"})
            print(json.dumps(dict(**meta, path=path.name), ensure_ascii=False), file=file)
