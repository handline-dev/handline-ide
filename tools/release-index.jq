# The releases a channel's app is offered, newest first, as the Mac release workflow lists them (gh release list --json
# tagName,name,publishedAt,isDraft,isLatest). An app is offered the highest build among its own channel and every more stable one:
# Canary reads Canary, Nightly and Stable; Nightly reads Nightly and Stable; Stable reads Stable. Run with --arg channel <name>.
def channelOf: if endswith(" (Canary)") then "canary" elif endswith(" (Nightly)") then "nightly" else "" end;
def reads: {canary: ["canary", "nightly"], nightly: ["nightly"], stable: []}[$channel];
def offered: . as $r | $r.isLatest or (reads | index($r.name | channelOf)) != null;
map(select(.isDraft == false and (.tagName | test("^v[0-9]+[.][0-9]+[.][0-9]+$")) and offered))
| sort_by(.tagName | ltrimstr("v") | split(".") | map(tonumber)) | reverse | .[]
| .tagName
