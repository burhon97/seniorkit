<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>{{ config('app.name') }}</title></head>
<body>
    @if (session('status'))
        <p role="status">{{ session('status') }}</p>
    @endif
</body>
</html>
