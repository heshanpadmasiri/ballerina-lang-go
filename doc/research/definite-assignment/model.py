#!/usr/bin/env python3
"""Executable model of the definite-assignment rules in definite-assignment.md.

It generates random structured programs, builds the control graph of every body
exactly as the document defines it, labels the graph with the single forward
pass, checks the rules, and then executes the program at random with the
instance semantics (fresh instance per declaration, closures capture
instances).  It reports

  * accepted programs with a run that reads an unassigned instance (must be 0),
  * back edges whose constraint the single pass does not satisfy (must be 0),

and repeats the experiment with deliberately broken rules, which must produce
violations.  Usage: model.py [programs] [seed]
"""
import random
import sys

# ---------------------------------------------------------------- programs
# stmt ::= ('decl',x) | ('asg',x) | ('ref',x) | ('if',[s],[s]) | ('while',[s])
#        | ('break',) | ('continue',) | ('return',) | ('lam',id,[s]) | ('call',)


class Gen:
    def __init__(self, rng):
        self.rng = rng
        self.nvar = 0
        self.nlam = 0

    def block(self, scope, depth, in_loop, n=None):
        scope = list(scope)
        out = []
        for _ in range(n if n is not None else self.rng.randint(1, 5)):
            s = self.stmt(scope, depth, in_loop)
            out.append(s)
            if s[0] == 'decl' and self.rng.random() < 0.5:
                out.append(('asg', s[1]))
            if s[0] in ('break', 'continue', 'return'):
                break
        return out

    def stmt(self, scope, depth, in_loop):
        r = self.rng
        kinds = ['decl', 'asg', 'asg', 'ref', 'ref', 'call']
        if depth < 3:
            kinds += ['if', 'if', 'while', 'lam']
        if in_loop:
            kinds += ['break', 'continue']
        kinds += ['return'] if r.random() < 0.15 else []
        k = r.choice(kinds)
        if k in ('asg', 'ref') and not scope:
            k = 'decl'
        if k == 'decl':
            self.nvar += 1
            x = 'v%d' % self.nvar
            scope.append(x)
            return ('decl', x)
        if k in ('asg', 'ref'):
            return (k, r.choice(scope))
        if k == 'if':
            return ('if', self.block(scope, depth + 1, in_loop), self.block(scope, depth + 1, in_loop))
        if k == 'while':
            return ('while', self.block(scope, depth + 1, True))
        if k == 'lam':
            self.nlam += 1
            return ('lam', self.nlam, self.block(scope, depth + 1, False))
        return (k,)


# ------------------------------------------------------------------ graphs
class Graph:
    def __init__(self):
        self.n = 1          # point 0 is the entry
        self.edges = []     # (p, action, q)

    def new(self):
        self.n += 1
        return self.n - 1

    def edge(self, p, a, q):
        self.edges.append((p, a, q))


def build_body(stmts, lambdas):
    g = Graph()
    build_block(g, stmts, 0, None, None, lambdas)
    return g


def build_block(g, stmts, p, brk, cont, lambdas):
    for s in stmts:
        if p is None:          # unreachable code: starts at a fresh, unconnected point
            p = g.new()
        p = build_stmt(g, s, p, brk, cont, lambdas)
    return p


def build_stmt(g, s, p, brk, cont, lambdas):
    k = s[0]
    if k in ('decl', 'asg', 'ref'):
        q = g.new()
        g.edge(p, (k, s[1]), q)
        return q
    if k == 'call':
        q = g.new()
        g.edge(p, ('call',), q)
        return q
    if k == 'lam':
        lambdas[s[1]] = s[2]
        q = g.new()
        g.edge(p, ('mk', s[1]), q)
        return q
    if k == 'if':
        t, f, out = g.new(), g.new(), g.new()
        g.edge(p, ('eps',), t)
        g.edge(p, ('eps',), f)
        for start, body in ((t, s[1]), (f, s[2])):
            e = build_block(g, body, start, brk, cont, lambdas)
            if e is not None:
                g.edge(e, ('eps',), out)
        return out
    if k == 'while':
        h, t, out = g.new(), g.new(), g.new()
        g.edge(p, ('eps',), h)
        g.edge(h, ('eps',), t)
        g.edge(h, ('eps',), out)
        e = build_block(g, s[1], t, out, h, lambdas)
        if e is not None:
            g.edge(e, ('eps',), h)
        return out
    if k == 'break':
        g.edge(p, ('eps',), brk)
        return None
    if k == 'continue':
        g.edge(p, ('eps',), cont)
        return None
    if k == 'return':
        return None
    raise AssertionError(k)


# ------------------------------------------------------------------- rules
def post(a, S, kill=True):
    if a[0] == 'asg':
        return S | {a[1]}
    if a[0] == 'decl':
        return S - {a[1]} if kill else S
    return S


def label(g, init, merge='and', kill=True):
    """Single forward pass.  Returns (S, reachable, back_edges)."""
    succ = {}
    for i, (p, a, q) in enumerate(g.edges):
        succ.setdefault(p, []).append(i)
    color, order, back = {}, [], set()

    def dfs(p):
        color[p] = 1
        for i in succ.get(p, []):
            q = g.edges[i][2]
            c = color.get(q, 0)
            if c == 1:
                back.add(i)
            elif c == 0:
                dfs(q)
        color[p] = 2
        order.append(p)
    sys.setrecursionlimit(100000)
    dfs(0)
    order.reverse()
    pred = {}
    for i, (p, a, q) in enumerate(g.edges):
        if i not in back and p in color:
            pred.setdefault(q, []).append(i)
    S = {0: frozenset(init)}
    for q in order[1:]:
        acc = None
        for i in pred[q]:
            p, a, _ = g.edges[i]
            v = post(a, S[p], kill)
            acc = v if acc is None else (acc & v if merge == 'and' else acc | v)
        S[q] = frozenset(acc)
    return S, set(color), back


def check_body(g, init, lambdas, graphs, mode, stats):
    """True when the body and every body it creates satisfies the rules."""
    S, reach, back = label(g, init, merge='or' if mode == 'union' else 'and', kill=(mode != 'nokill'))
    ok = True
    for i, (p, a, q) in enumerate(g.edges):
        if p not in reach:
            continue
        if i in back and not S[q] <= post(a, S[p]):
            stats['backedge_violations'] += 1
        if a[0] == 'ref' and a[1] not in S[p] and mode != 'noref':
            ok = False
        if a[0] == 'mk':
            entry = S[p] if mode != 'lamall' else S[p] | all_vars(g)
            ok = check_body(graphs[a[1]], entry, lambdas, graphs, mode, stats) and ok
    return ok


def all_vars(g):
    return {a[1] for _, a, _ in g.edges if a[0] in ('decl', 'asg', 'ref')}


# --------------------------------------------------------------- execution
def run(graphs, rng, steps=400):
    """One random execution.  Returns True when it reads an unassigned instance."""
    succ = {}
    for name, g in graphs.items():
        d = {}
        for (p, a, q) in g.edges:
            d.setdefault(p, []).append((a, q))
        succ[name] = d
    assigned, fresh, closures = set(), [0], []
    stack = [['main', 0, {}]]
    for _ in range(steps):
        if not stack:
            return False
        act = stack[-1]
        outs = succ[act[0]].get(act[1])
        if not outs:
            stack.pop()
            continue
        a, q = rng.choice(outs)
        env = act[2]
        act[1] = q
        if a[0] == 'decl':
            fresh[0] += 1
            act[2] = dict(env)
            act[2][a[1]] = fresh[0]
        elif a[0] == 'asg':
            assigned.add(env[a[1]])
        elif a[0] == 'ref':
            if env[a[1]] not in assigned:
                return True
        elif a[0] == 'mk':
            closures.append((a[1], dict(env)))
        elif a[0] == 'call' and closures:
            lam, cenv = rng.choice(closures)
            stack.append([lam, 0, dict(cenv)])
    return False


def experiment(count, seed, mode):
    rng = random.Random(seed)
    stats = {'accepted': 0, 'rejected': 0, 'accepted_wrong': 0, 'rejected_wrong': 0, 'backedge_violations': 0}
    for _ in range(count):
        gen = Gen(rng)
        prog = gen.block([], 0, False, n=rng.randint(3, 8))
        lambdas = {}
        graphs = {'main': build_body(prog, lambdas)}
        done = set()
        while set(lambdas) - done:      # bodies nested in bodies
            for lam in list(set(lambdas) - done):
                graphs[lam] = build_body(lambdas[lam], lambdas)
                done.add(lam)
        ok = check_body(graphs['main'], set(), lambdas, graphs, mode, stats)
        wrong = any(run(graphs, rng) for _ in range(60))
        stats['accepted' if ok else 'rejected'] += 1
        if wrong:
            stats['accepted_wrong' if ok else 'rejected_wrong'] += 1
    return stats


if __name__ == '__main__':
    count = int(sys.argv[1]) if len(sys.argv) > 1 else 20000
    seed = int(sys.argv[2]) if len(sys.argv) > 2 else 1
    for mode, what in (('rules', 'the rules as stated'),
                       ('nokill', 'declaration does not remove the variable (relies on scoping)'),
                       ('union', 'BROKEN: merge keeps a variable assigned on either path'),
                       ('lamall', 'BROKEN: a closure body assumes every variable is assigned'),
                       ('noref', 'BROKEN: references are not checked')):
        s = experiment(count, seed, mode)
        print('%-7s %s' % (mode, what))
        print('        accepted %(accepted)d (with a bad run: %(accepted_wrong)d), '
              'rejected %(rejected)d (with a bad run: %(rejected_wrong)d), '
              'back-edge violations %(backedge_violations)d' % s)
