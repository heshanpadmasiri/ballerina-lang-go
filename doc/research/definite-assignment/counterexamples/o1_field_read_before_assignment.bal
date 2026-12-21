// An object `init` method reads a field before assigning it.
import ballerina/io;

class C {
    string b;

    function init() {
        io:println(self.b.length());
        self.b = "s";
    }
}

public function main() {
    C c = new;
    io:println(c.b);
}
