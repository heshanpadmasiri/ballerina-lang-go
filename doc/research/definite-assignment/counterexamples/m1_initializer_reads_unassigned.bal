// A module variable initializer reads a module variable that `init` assigns later.
import ballerina/io;

int g;
int h = g + 1;

function init() {
    g = 5;
}

public function main() {
    io:println(h);
}
