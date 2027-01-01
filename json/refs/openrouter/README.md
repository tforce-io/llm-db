Source, which lists only models with text output unless `output_modalities` is set:

```
curl "https://openrouter.ai/api/v1/models?output_modalities=all"
```

Download the catalog, combine its models into one object keyed by `id`, and reformat:

```
go run . update-reference openrouter
```
