from django.urls import path

from notes.views import NoteDetail

urlpatterns = [path("notes/<int:pk>/", NoteDetail.as_view())]
