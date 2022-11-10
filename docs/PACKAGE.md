# Riverglass preview package

Extract the archive on the operating system and architecture shown in its name.
From the extracted directory, run the included workbench without installing any
dependencies.

```sh
./riverglass serve --web web --model model.json --rooms rooms
```

Open [the local workbench](http://127.0.0.1:7310/). Room snapshots are created
on first use inside the extracted directory. The game and analysis run without
an internet connection.

This preview includes a small original learned checkpoint with a policy head
for every table profile. Its 800 hands of training per profile are sized for
local play and packaging tests. See the manifest for the executable revision
and the repository's experiment plan for the separate strength campaigns.

The preview archive includes no prior room snapshots, private invites or user
credentials.
