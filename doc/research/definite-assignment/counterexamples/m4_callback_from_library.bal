// A function of this module is passed to a library function, which calls it during initialization.
import ballerina/io;

int g;
int[] xs = [1, 2].map(addG);

function addG(int i) returns int => i + g;

function init() {
    g = 10;
}

public function main() {
    io:println(xs);
}
