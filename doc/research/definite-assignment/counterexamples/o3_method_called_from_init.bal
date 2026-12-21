// An object `init` method calls another method of the object while a field is unassigned.
import ballerina/io;

class C {
    string b;

    function init() {
        self.show();
        self.b = "s";
    }

    function show() {
        io:println(self.b.length());
    }
}

public function main() {
    C c = new;
    io:println(c.b);
}
