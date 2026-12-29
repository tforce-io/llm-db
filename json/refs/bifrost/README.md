Source:

```
curl https://getbifrost.ai/datasheet -o json/refs/bifrost/datasheet.json
```

```
curl https://getbifrost.ai/datasheet/model-parameters -o json/refs/bifrost/model-parameters.json
```

Download and reformat both files:

```
go run . update-reference bifrost
```
