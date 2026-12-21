// `init` calls a function that reads a module variable `init` has not assigned yet.
import ballerina/io;

int g;

function init() {
    show();
    g = 5;
}

function show() {
    io:println(g);
}

public function main() {
}
