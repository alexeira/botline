ObjC.import('AppKit');
const pb = $.NSPasteboard.generalPasteboard;
let last = pb.changeCount;
while (true) {
  delay(0.25);
  const c = pb.changeCount;
  if (c === last) continue;
  last = c;
  const types = ObjC.deepUnwrap(pb.types) || [];
  const concealed = types.indexOf('org.nspasteboard.ConcealedType') >= 0;
  const s = pb.stringForType($.NSPasteboardTypeString);
  console.log(JSON.stringify({ text: concealed || s.isNil() ? null : s.js, concealed: concealed }));
}
