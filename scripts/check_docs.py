import pathlib
import re
import xml.etree.ElementTree as xml

ROOT = pathlib.Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
links = re.compile(r"(?<!!)\[[^\]]+\]\(([^)]+)\)")

def check():
    for p in [ROOT / "README.md", *DOCS.rglob("*.md")]:
        text = p.read_text()
        if "\N{EM DASH}" in text:
            raise ValueError(f"em dash in {p.relative_to(ROOT)}")
        for match in links.finditer(text):
            target = match.group(1).split("#", 1)[0]
            if not target or "://" in target:
                continue
            if not (p.parent / target).exists():
                raise ValueError(f"broken relative link {target} in {p.relative_to(ROOT)}")
    diagrams = sorted((DOCS / "diagrams").glob("*.dot"))
    if len(diagrams) < 12:
        raise ValueError("missing editable diagrams")
    for path in diagrams:
        if not path.stat().st_size:
            raise ValueError(f"empty diagram {path.name}")
        tree = xml.parse(path.with_suffix(".svg")).getroot()
        ns = "{http://www.w3.org/2000/svg}"
        if tree.tag != ns + "svg" or len(tree.findall(".//" + ns + "text")) < 8:
            raise ValueError(f"incomplete SVG export for {path.name}")
    print(f"Checked Markdown links and {len(diagrams)} SVG exports.")

if __name__ == "__main__":
    check()
