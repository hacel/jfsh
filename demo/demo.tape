Output demo/demo.gif

Set Shell "bash"
Set FontSize 14
Set Width 800
Set Height 600
Set Framerate 20
Set Padding 0
Set TypingSpeed 65ms

Hide
Type `tmp=$(mktemp -d) && cp demo/demo.yaml "$tmp/jfsh.yaml" && go build -o "$tmp/jfsh" . && "$tmp/jfsh" -c "$tmp/jfsh.yaml" --state "$tmp/state.yaml"; rm -rf "$tmp"` Enter
Sleep 4s
Show

# Resume
Sleep 0.6s
Down Sleep 0.2s Down Sleep 0.3s

# Hop to Libraries
Right Sleep 0.1s
Right Sleep 0.1s
Right Sleep 0.7s

# Movies + live filter
Enter Sleep 0.7s
Type "/llama"
Enter Sleep 0.8s
Backspace Sleep 0.4s

# Shows -> Pioneer One (breadcrumbs)
Down Sleep 0.25s
Enter Sleep 0.7s
Enter Sleep 0.9s
Down Sleep 0.2s Down Sleep 0.4s
Escape Sleep 0.3s
Escape Sleep 0.4s

# Search
Right Sleep 0.3s
Type "/great"
Enter Sleep 1s

# Config TUI (Skip Segments)
Type "," Sleep 0.6s
Down Sleep 0.15s Down Sleep 0.15s Down Sleep 0.3s
Enter Sleep 0.45s
Enter Sleep 0.3s
Down Sleep 0.2s
Enter Sleep 0.55s
Escape Sleep 0.9s
Type "," Sleep 0.5s
