// An object `init` method passes `self` to a function while a field is unassigned.
import ballerina/io;

class C {
    string b;

    function init() {
        show(self);
        self.b = "s";
    }
}

function show(C c) {
    io:println(c.b.length());
}

public function main() {
    C c = new;
    io:println(c.b);
}
