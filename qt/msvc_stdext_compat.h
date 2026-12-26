#pragma once
// Compatibilite Qt 5.15.2 avec les STL MSVC recentes (VS 2026, _MSC_VER >= 1950).
// Qt 5.15 definit QT_MAKE_CHECKED_ARRAY_ITERATOR / QT_MAKE_UNCHECKED_ARRAY_ITERATOR
// vers stdext::make_*_array_iterator, retires des STL recentes. Les en-tetes Qt
// (qvector.h, qlist.h, qvarlengtharray.h) n'utilisent ces iterateurs que comme
// pointeurs bornes par leurs propres tailles : fournir le retour pointeur direct
// suffit et conserve les algorithmes std::equal / std::copy.
#if defined(_MSC_VER) && _MSC_VER >= 1950
#include <cstddef>

namespace stdext {
template <typename T> inline T* make_checked_array_iterator(T* ptr, std::size_t) noexcept {
    return ptr;
}

template <typename T> inline T* make_unchecked_array_iterator(T* ptr) noexcept {
    return ptr;
}
} // namespace stdext
#endif
