package com.example.notes.note;

import static org.springframework.security.test.web.servlet.request.SecurityMockMvcRequestPostProcessors.jwt;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.http.MediaType;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.web.servlet.MockMvc;

@WebMvcTest(NoteController.class)
class NoteControllerTest {
    @Autowired
    MockMvc mvc;
    @MockitoBean
    NoteService service;

    @Test
    void rejectsAnonymousRequests() throws Exception {
        mvc.perform(get("/notes")).andExpect(status().isUnauthorized());
    }

    @Test
    void rejectsBlankTitle() throws Exception {
        mvc.perform(post("/notes").with(jwt()).contentType(MediaType.APPLICATION_JSON)
                .content("{\"title\":\"\",\"body\":\"x\"}"))
                .andExpect(status().isBadRequest());
    }
}
