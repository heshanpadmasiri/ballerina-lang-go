// A module variable of object type is read, through a function, before `init` assigns it.
import ballerina/io;

class D {
    int v = 7;
}

D g;

function init() {
    show();
    g = new;
}

function show() {
    io:println(g.v);
}

public function main() {
}
