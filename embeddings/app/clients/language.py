"""Reference phrases for removing the language bias of text embeddings.

The model encodes the language of a query along with its meaning, so Cyrillic
queries drift towards images with Cyrillic text and Eastern European scenes.
The difference between the average English and the average Cyrillic embedding of
the same phrases is that drift; adding it to a query cancels it out.
"""

import re

# (English, Ukrainian, Macedonian). Everyday phrases with the same meaning.
PHRASES = [
    ("house", "будинок", "куќа"),
    ("a girl smiling", "дівчина усміхається", "девојка се смее"),
    ("city at night", "місто вночі", "град ноќе"),
    ("flowers", "квіти", "цвеќиња"),
    ("computer", "комп'ютер", "компјутер"),
    ("people dancing", "люди танцюють", "луѓе танцуваат"),
    ("red dress", "червона сукня", "црвен фустан"),
    ("snow", "сніг", "снег"),
    ("a boy with a ball", "хлопчик з м'ячем", "момче со топка"),
    ("coffee", "кава", "кафе"),
    ("funny picture", "смішна картинка", "смешна слика"),
    ("mountain", "гора", "планина"),
    ("train", "потяг", "воз"),
    ("hands", "руки", "раце"),
    ("fish", "риба", "риба"),
    ("doctor", "лікар", "доктор"),
    ("drawing", "малюнок", "цртеж"),
    ("music", "музика", "музика"),
    ("green eyes", "зелені очі", "зелени очи"),
    ("family", "сім'я", "семејство"),
    ("window", "вікно", "прозорец"),
    ("football", "футбол", "фудбал"),
    ("king", "король", "крал"),
    ("bread", "хліб", "леб"),
    ("robot", "робот", "робот"),
    ("rain", "дощ", "дожд"),
    ("beautiful sunset", "гарний захід сонця", "убаво зајдисонце"),
    ("a person running", "людина біжить", "човек трча"),
    ("book", "книга", "книга"),
    ("tired", "втомлений", "уморен"),
]


def is_cyrillic(text: str) -> bool:
    """Whether most letters of the text are Cyrillic."""
    letters = [char for char in text if char.isalpha()]
    cyrillic = re.findall(r"[\u0400-\u052f]", text)
    return len(cyrillic) * 2 > len(letters)
