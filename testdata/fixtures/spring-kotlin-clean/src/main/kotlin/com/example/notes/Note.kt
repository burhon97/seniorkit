package com.example.notes

import jakarta.persistence.Entity
import jakarta.persistence.GeneratedValue
import jakarta.persistence.Id

@Entity
class Note(
    var ownerId: String,
    var title: String,
    @Id @GeneratedValue var id: Long? = null,
)
