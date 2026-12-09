package sample;

import static org.junit.jupiter.api.Assertions.assertEquals;

import org.junit.jupiter.api.Test;

class CalcTest {
    @Test
    void addsNumbers() {
        assertEquals(6, Calc.add(2, 3));
    }
}
