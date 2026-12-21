// Both variables have initializers. `a` is initialized first, through a function that reads `b`.
import ballerina/io;

int a = f();

function f() returns int => b;

int b = 2;

public function main() {
    io:println(a);
}
