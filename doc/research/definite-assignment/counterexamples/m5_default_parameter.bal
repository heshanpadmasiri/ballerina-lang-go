// A parameter default reads a module variable; `init` calls the function before assigning it.
import ballerina/io;

int g;

function show(int a = g) {
    io:println(a);
}

function init() {
    show();
    g = 1;
}

public function main() {
}
