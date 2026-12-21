// Not a soundness problem: the analyzer rejects this, although the specification allows it.
// `init` returns an error before assigning the field, so no object with an unassigned field exists.
import ballerina/io;

class C {
    int a;

    function init(boolean bad) returns error? {
        if bad {
            return error("bad");
        }
        self.a = 1;
    }
}

public function main() returns error? {
    C c = check new (false);
    io:println(c.a);
}
