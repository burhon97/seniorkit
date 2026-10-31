from django.db import connection
from django.shortcuts import render
from django.utils.safestring import mark_safe


def search(request):
    with connection.cursor() as cursor:
        cursor.execute("SELECT id, title FROM blog_post WHERE title LIKE '%%%s%%'" % request.GET["q"])
        posts = cursor.fetchall()
    return render(request, "blog/search.html", {"posts": posts, "q": mark_safe(request.GET["q"])})
