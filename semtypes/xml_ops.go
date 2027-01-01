// Copyright (c) 2026, WSO2 LLC. (http://www.wso2.com).
//
// WSO2 LLC. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package semtypes

type xmlOps struct{}

var (
	xmlSubtypeRo               = xmlSubtypeFrom(xmlPrimitiveRoMask, bddAtom(new(createXMLRecAtom(xmlPrimitiveRoSingleton))))
	xmlSubtypeTop              = xmlSubtypeFrom(xmlPrimitiveAllMask, bddAll())
	_             basicTypeOps = &xmlOps{}
)

func (x *xmlOps) Union(d1 subtypeData, d2 subtypeData) subtypeData {
	v1 := d1.(*xmlSubtype)
	v2 := d2.(*xmlSubtype)
	primitives := (v1.Primitives | v2.Primitives)
	return createXmlSubtype(primitives, bddUnion(v1.Sequence, v2.Sequence))
}

func (x *xmlOps) Intersect(d1 subtypeData, d2 subtypeData) subtypeData {
	v1 := d1.(*xmlSubtype)
	v2 := d2.(*xmlSubtype)
	primitives := (v1.Primitives & v2.Primitives)
	return createXmlSubtypeOrEmpty(primitives, bddIntersect(v1.Sequence, v2.Sequence))
}

func (x *xmlOps) Diff(d1 subtypeData, d2 subtypeData) subtypeData {
	v1 := d1.(*xmlSubtype)
	v2 := d2.(*xmlSubtype)
	primitives := (v1.Primitives & (^v2.Primitives))
	return createXmlSubtypeOrEmpty(primitives, bddDiff(v1.Sequence, v2.Sequence))
}

func (x *xmlOps) complement(d subtypeData) subtypeData {
	return x.Diff(xmlSubtypeTop, d)
}

func (x *xmlOps) IsEmpty(cx Context, t subtypeData) bool {
	sd := t.(*xmlSubtype)
	if sd.Primitives != 0 {
		return false
	}
	return x.xmlBddEmpty(cx, sd.Sequence)
}

func (x *xmlOps) xmlBddEmpty(cx Context, bdd bdd) bool {
	return bddEvery(cx, bdd, conjunctionNil, conjunctionNil, xmlFormulaIsEmpty)
}

// xmlFormulaIsEmpty reports whether no sequence of two or more items has only items of every kind set in pos and, for
// each kind set in neg, an item outside it. Adjacent text items coalesce, so such a sequence has an item that is not
// text, and that item can be repeated between the others.
func xmlFormulaIsEmpty(cx Context, pos conjunctionHandle, neg conjunctionHandle) bool {
	kinds := xmlPrimitiveSingleton
	for p := pos; p != conjunctionNil; p = cx.conjunctionNext(p) {
		kinds &= cx.conjunctionAtom(p).(*recAtom).index()
	}
	if kinds&^xmlPrimitiveText == 0 {
		return true
	}
	for n := neg; n != conjunctionNil; n = cx.conjunctionNext(n) {
		if kinds&^cx.conjunctionAtom(n).(*recAtom).index() == 0 {
			return true
		}
	}
	return false
}
