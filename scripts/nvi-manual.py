#!/usr/bin/env python3
"""Write docs/nvi.md, the nvi reference manual, from its Texinfo source.

    scripts/nvi-manual.py /path/to/nvi > docs/nvi.md

The source is docs/vi.ref in the nvi tree. It uses a small set of Texinfo
commands and the macros of its ref.texi, and this reads just those; anything
else is an error. The Texinfo was itself converted from roff, by a program that
left some roff escapes and lost some spaces, which are put right here.

The line numbers in docs/nvi-index.md belong to the file this writes.
"""
import os
import re
import sys

WIDTH = 79

# Slips in the source that no general rule covers.
FIXUPS = [
    ('@QT{1,2,3,5}print', '@QT{1,2,3,5print}'),
    ('@LI{}"<character>" ), ', '@LI{"<character>"}),'),
    ('@item @strong{shellmeta', '@IP{shellmeta'),
    ('@CO{exp}', '@CO{ex}'),
]

PROGRAMS = {'vi', 'ex', 'nvi', 'nex', 'view', 'cscope', 'elvis'}

# Chapters whose entries are commands or options, shown in code font.
CODE_CHAPTERS = {
    'Tags, Tag Stacks, and Cscope', 'Scripting Languages', 'Vi Commands',
    'Vi Text Input Commands', 'Ex Commands', 'Set Options',
}


def load(path):
    out = []
    for line in open(path, encoding='latin-1').read().replace('}@IP{', '}.\n@IP{').split('\n'):
        if line.startswith('@comment'):
            continue
        m = re.match(r'@include (\S+)', line)
        if m:
            if m[1] != 'ref.texi':
                out += load(os.path.join(os.path.dirname(path), m[1]))
            continue
        out.append(line)
    return out


def tidy(line):
    for old, new in FIXUPS:
        line = line.replace(old, new)
    line = line.replace('\\e', '\\').replace("\\'}", "'}").replace('\\.}', '.}')
    # "@CO{ex}  ," is "ex,", and "@LI{count}lines" is "count lines".
    line = re.sub(r'(?<!@)\}[ \t]+([,.;:]|\)[,.]?)(?=\s|$)', r'}\1', line)
    line = re.sub(r'(@LI\{(?:[^}@]|@[{}@])*\})(?=[A-Za-z(-])', r'\1 ', line)
    return line


def code(s):
    if not s:
        return ''
    if '`' in s:
        return '`` ' + s + ' ``'
    if s[0] == ' ' and s[-1] == ' ' and s.strip():
        return '` ' + s + ' `'
    return '`' + s + '`'


def escape(s):
    s = s.replace('``', '"').replace("''", '"')
    return re.sub(r'([\\`*<|]|(?<![^\W_])_|_(?![^\W_]))', r'\\\1', s)


def bold(s):
    if s.lower() in PROGRAMS:
        return '**' + s + '**'
    return code(s)


def argument(s, i):
    """The raw text of a {...} argument that opens at i, and the index after."""
    j = i + 1
    depth = 1
    while True:
        if s[j] == '@':
            j += 2
            continue
        if s[j] == '{':
            depth += 1
        elif s[j] == '}':
            depth -= 1
            if depth == 0:
                return s[i + 1:j], j + 1
        j += 1


def plain(s):
    """The characters s stands for, without any font."""
    out = ''
    i = 0
    while i < len(s):
        if s[i] != '@':
            out += s[i]
            i += 1
            continue
        m = re.match(r'@([A-Za-z]+)\{', s[i:])
        if m:
            arg, i = argument(s, i + m.end() - 1)
            out += plain(arg)
        else:
            out += '' if s[i + 1] == ':' else s[i + 1]
            i += 2
    return out


chapters = []


def slug(heading):
    """The anchor GitHub gives a heading."""
    if heading.startswith('`` '):
        heading = heading[3:-3]
    return re.sub(r'[^\w -]', '', heading.lower()).replace(' ', '-')


def chapter(title):
    return '%d. %s' % (chapters.index(title) + 1, title)


def inline(s):
    out = ''
    i = 0
    while i < len(s):
        if s[i] != '@':
            j = s.find('@', i)
            j = len(s) if j < 0 else j
            out += escape(s[i:j])
            i = j
            continue
        m = re.match(r'@([A-Za-z]+)\{', s[i:])
        if not m:
            c = s[i + 1]
            if c not in '@{}:':
                raise SystemExit('unknown command: ' + s[i:i + 40])
            out += '' if c == ':' else c
            i += 2
            continue
        name = m[1]
        raw, i = argument(s, i + m.end() - 1)
        a = plain(raw)
        if name == 'EV':
            out += '/'.join('**' + x + '**' for x in a.split(','))
        elif name in ('CO', 'strong'):
            out += bold(a)
        elif name in ('LI', 'OP', 'PQ', 'QT', 'QC', 'code'):
            out += code(a)
        elif name == 'QB':
            title = {'Additional Features': 'Additional Features in Nex/Nvi'}.get(a, a)
            out += '"[%s](#%s)"' % (a, slug(chapter(title))) if title in chapters else '"%s"' % a
        elif name == 'QQ':
            out += '"' + escape(a) + '"'
        elif name == 'XR':
            page, section = a.split(',')
            out += '*%s*(%s)' % (escape(page), section)
        elif name == 'command':
            out += '*' + escape(a) + '*'
        elif name == 'emph':
            out += '*' + escape(a) + '*'
        elif name == 'label':
            out += '**' + a + '**'
        elif name == 'copyright':
            out += '(c)'
        else:
            raise SystemExit('unknown command: @' + name)
    return out


def fill(text, first, rest):
    """Wrap text; no line may start with what Markdown takes for a block."""
    lines = []
    cur = first
    empty = True
    for w in text.split():
        if (not empty and len(cur) + 1 + len(w) > WIDTH
                and not re.match(r'>|([-+*]|#+|=+|-+|~~~+|\d+[.)])$', w)):
            lines.append(cur)
            cur = rest + w
        else:
            cur += ('' if empty else ' ') + w
        empty = False
    lines.append(cur)
    return lines


class Writer:
    def __init__(self):
        self.out = []
        self.words = []
        self.prefix = None      # what the next paragraph starts with
        self.indent = ''
        self.stack = []
        self.chapter = ''
        self.pending = []       # index entries waiting for their heading
        self.index = []
        self.slugs = {}
        self.tight = False      # the last block was an item of a table

    def flush(self):
        text = ' '.join(self.words).strip()
        self.words = []
        if not text:
            return
        first = self.indent if self.prefix is None else self.prefix
        body = inline(text)
        item = self.prefix is not None and self.stack and self.stack[-1][0] == 'table'
        if self.out and self.out[-1] != '' and not (item and self.tight):
            self.out.append('')
        self.out += fill(body, first, self.indent)
        self.tight = bool(item)
        self.prefix = None

    def line(self, s):
        self.out.append(s)

    def heading(self, level, text):
        self.flush()
        self.tight = False
        if self.out and self.out[-1] != '':
            self.out.append('')
        anchor = slug(text)
        n = self.slugs.get(anchor, 0)
        self.slugs[anchor] = n + 1
        if n:
            anchor += '-%d' % n
        if self.pending and not any(c.isalnum() for e in self.pending for c in e):
            # The heading may have no letters to make an anchor of.
            anchor = 'key%d-%s' % (chapters.index(self.chapter) + 1,
                                   '-'.join('%02x' % ord(c) for c in self.pending[0]))
            if any(anchor == a for _, _, a in self.index):
                anchor += '-1'
            self.line('<a id="%s"></a>' % anchor)
            self.line('')
        for e in self.pending:
            self.index.append((e, self.chapter, anchor))
        self.pending = []
        self.line('#' * level + ' ' + text)

    def entry(self, text):
        if self.chapter in CODE_CHAPTERS or '<' in text:
            text = code(text)
        self.heading(3, text)

    def block(self, rows):
        self.flush()
        if self.out[-1] != '':
            self.out.append('')
        self.tight = False
        self.out += [self.indent + '```text'] + [(self.indent + r).rstrip() for r in rows] + [self.indent + '```']

    def push(self, kind):
        self.flush()
        self.stack.append([kind, 0, self.indent, self.prefix])

    def pop(self):
        self.flush()
        self.indent, self.prefix = self.stack.pop()[2:]
        self.tight = False

    def item(self, arg):
        self.flush()
        top = self.stack[-1]
        top[1] += 1
        if top[0] == 'enumerate':
            self.prefix = top[2] + '%d. ' % top[1]
            self.indent = ' ' * len(self.prefix)
        elif top[0] == 'table':
            arg = plain(arg)
            self.indent = top[2] + '  '
            # Two kinds of bullet, so that a table of arguments and the
            # Line/Column/Options after it stay two lists.
            if arg.endswith(':'):
                self.prefix = top[2] + '- '
                self.words.append('@label{' + arg + '}')
            else:
                self.prefix = top[2] + '* ' + code(arg) + ': '


def synopsis(rest):
    parts = []
    i = 0
    while i < len(rest):
        if rest[i] == ' ':
            i += 1
        elif rest[i] == '{':
            a, i = argument(rest, i)
            parts.append(plain(a))
        else:
            j = rest.find(' ', i)
            j = len(rest) if j < 0 else j
            parts.append(plain(rest[i:j]))
            i = j
    return ' '.join(p for p in parts if p)


def main():
    lines = [tidy(l) for l in load(os.path.join(sys.argv[1], 'docs/vi.ref/vi.texi'))]
    chapters.extend(l[9:].strip() for l in lines if l.startswith('@chapter '))
    w = Writer()

    # The title page, whose layout commands mean nothing here.
    top = lines.index('@titlepage')
    end = lines.index('@end titlepage')
    page = lines[top + 1:end]
    abstract = page.index('@center @emph{Abstract}')
    thanks = page.index('@center@emph{Acknowledgements}')
    w.line('<!-- Generated by scripts/nvi-manual.py from docs/vi.ref in the nvi source. -->')
    w.line('')
    w.line('# Vi/Ex Reference Manual')
    for l in page[:abstract]:
        if l.startswith('@center') and 'titlefont' not in l and '@today' not in l:
            text = re.sub(r'\s+', ' ', plain(l[8:])).strip()
            if '@emph' in l:
                w.line('')
                w.line('*' + text + '*' + ('\\' if 'Bostic' in text else ''))
            else:
                w.line(text + ('' if text.endswith('94720') else '\\'))
    w.heading(2, 'Abstract')
    for l in page[abstract + 1:thanks]:
        if l.startswith('Copyright') or l.startswith('@hskip') or l.startswith('@vskip'):
            continue
        if l == '' or l.startswith('@page'):
            w.flush()
        else:
            w.words.append(l)
    w.flush()
    w.heading(2, 'Copyright')
    w.line('')
    notice = [l for l in page if l.startswith('Copyright @copyright')]
    holder = [l for l in page if l.startswith('@hskip')]
    for n, h in zip(notice, holder):
        text = inline(n.replace('@*', '').strip()) + ' ' + re.sub(r'@hskip \S+ |@\*', '', h)
        w.line('- ' + re.sub(r'\s+', ' ', text))
    w.heading(2, 'Acknowledgements')
    for l in page[thanks + 1:]:
        if l == '' or l.startswith('@sp'):
            w.flush()
        else:
            w.words.append(l)
    w.heading(2, 'Contents')
    w.line('')
    for i, c in enumerate(chapters):
        w.line('%d. [%s](#%s)' % (i + 1, c, slug(chapter(c))))

    i = end + 1
    while i < len(lines):
        l = lines[i]
        i += 1
        if l == '@bye':
            break
        if l in ('@contents', '@page') or l == '@itemize @bullet' or l == '@end itemize':
            w.flush()
        elif l == '' or l.startswith('@sp '):
            w.flush()
        elif l.startswith('@chapter '):
            title = l[9:].strip()
            w.pending = []
            w.chapter = title
            w.heading(2, chapter(title))
        elif l.startswith('@cindex '):
            t = plain(l[8:].strip())
            if len(t) > 2 and t[0] == t[-1] == '"':
                t = t[1:-1]
            w.pending.append(t)
        elif l.startswith('@printindex'):
            w.flush()
            w.line('')
            names = {}
            for e, c, a in w.index:
                names.setdefault(e, []).append('[%s](#%s)' % (c, a))
            for e in sorted(names, key=lambda e: (e[0].isalnum(), e.lower(), e)):
                w.line('- %s: %s' % (code(e), ', '.join(names[e])))
        elif l.startswith('@IP{'):
            a, _ = argument(l, 3)
            w.entry(plain(a))
        elif l.startswith('@deftypefn'):
            w.entry(synopsis(re.sub(r'^@deftypefnx?\s+\S+\s*', '', l)))
        elif l == '@end deftypefn':
            w.flush()
        elif l.startswith('@table'):
            w.push('table')
        elif l == '@enumerate':
            w.push('enumerate')
        elif l in ('@end table', '@end enumerate'):
            w.pop()
        elif l.startswith('@item'):
            w.item(l[5:].strip())
        elif l.startswith('@multitable'):
            rows = []
            while lines[i] != '@end multitable':
                rows.append([plain(c).strip() for c in lines[i][5:].split('@tab')])
                i += 1
            i += 1
            widths = [max(len(r[k]) for r in rows if k < len(r)) + 2 for k in range(len(rows[0]))]
            w.block([''.join(c.ljust(n) for c, n in zip(r, widths)) for r in rows])
        elif l == '@example':
            rows = []
            while lines[i] != '@end example':
                rows.append(plain(lines[i]))
                i += 1
            i += 1
            w.block(rows)
        elif re.match(r'@(LI|CO|OP|QT|QC|QB|QQ|PQ|EV|XR|code|emph|strong|command)\{', l) or not l.startswith('@'):
            w.words.append(l)
        else:
            raise SystemExit('unknown line: ' + l)
    w.flush()
    text = '\n'.join(w.out).rstrip() + '\n'
    sys.stdout.write(re.sub(r'\n{3,}', '\n\n', text))


main()
