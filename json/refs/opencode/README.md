Sources:

```
curl https://models.dev/api.json -o json/refs/opencode/api.json
```

```
curl https://models.dev/models.json -o json/refs/opencode/models.json
```

Download and reformat both files:

```
go run . update-reference opencode
```
